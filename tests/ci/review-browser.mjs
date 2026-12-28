// Exercise only the freshly exported offline page in a disposable Chrome process.
// The browser speaks over private pipes, with no debugging socket or user profile.
import {spawn} from 'node:child_process';
import {once} from 'node:events';
import {readFileSync} from 'node:fs';
import {join} from 'node:path';
import {pathToFileURL} from 'node:url';

const [browser, kit, temp, width, view = 'review'] = process.argv.slice(2);
if (!['review', 'compare'].includes(view)) throw new Error('Unknown offline page');
const chrome = spawn(browser, [
  '--headless', '--disable-background-networking', '--no-default-browser-check',
  '--no-first-run', '--disable-extensions', '--disable-sync', '--disable-dev-shm-usage',
  '--disable-component-update', '--disable-gpu', '--host-resolver-rules=MAP * ~NOTFOUND',
  '--user-data-dir=' + join(temp, 'profile'), '--remote-debugging-pipe', 'about:blank'
], {stdio: ['ignore', 'ignore', 'ignore', 'pipe', 'pipe']});

let serial = 0;
let buffer = '';
let sessionId;
const replies = new Map();
const deadline = setTimeout(() => chrome.kill('SIGKILL'), 35000);
const stopped = once(chrome, 'exit');
chrome.stdio[4].setEncoding('utf8');
chrome.stdio[4].on('data', chunk => {
  buffer += chunk;
  const messages = buffer.split('\0');
  buffer = messages.pop();
  for (const message of messages) {
    const {id, result, error} = JSON.parse(message);
    if (!replies.has(id)) continue;
    const {resolve, reject} = replies.get(id);
    replies.delete(id);
    if (error) reject(new Error(error.message));
    else resolve(result);
  }
});
chrome.on('exit', () => {
  for (const {reject} of replies.values()) reject(new Error('Chrome exited before the review finished'));
});
function call(method, params = {}) {
  return new Promise((resolve, reject) => {
    const id = ++serial;
    replies.set(id, {resolve, reject});
    chrome.stdio[3].write(JSON.stringify({id, method, params, sessionId}) + '\0');
  });
}

try {
  const {targetId} = await call('Target.createTarget', {url: 'about:blank'});
  ({sessionId} = await call('Target.attachToTarget', {targetId, flatten: true}));
  await call('Emulation.setDeviceMetricsOverride', {
    width: Number(width), height: 870, deviceScaleFactor: 1, mobile: false
  });
  await call('Page.enable');
  const url = pathToFileURL(join(kit, view === 'compare' ? 'Compare.html' : 'Review.html')).href;
  const {errorText} = await call('Page.navigate', {url});
  if (errorText) throw new Error(errorText);
  // Wait for this document, not the load event of the initial blank tab.
  for (;;) {
    const state = await call('Runtime.evaluate', {
      expression: 'document.readyState === "complete" && location.href', returnByValue: true
    });
    if (state.result.value === url) break;
    await new Promise(resolve => setTimeout(resolve, 25));
  }
  const controls = readFileSync(new URL('./' + view + '.js', import.meta.url), 'utf8');
  const {result, exceptionDetails} = await call('Runtime.evaluate', {
    expression: controls, awaitPromise: true, returnByValue: true
  });
  if (exceptionDetails || result.value?.width !== Number(width)) {
    throw new Error(view + ' did not finish at the requested width: ' + width);
  }
  process.stdout.write(JSON.stringify(result.value));
} finally {
  if (chrome.exitCode === null && chrome.signalCode === null) chrome.kill();
  await stopped;
  clearTimeout(deadline);
}
