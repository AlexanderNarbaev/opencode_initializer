const http = require('http');
const fs = require('fs');
const path = require('path');
const { execSync, execFileSync, exec, spawnSync } = require('child_process');

const rawPort = process.env.GUI_PORT || process.env.METRICS_EXPORTER_PORT || '4200';
const PORT = parseInt(rawPort) || 4200;
const HOME = process.env.HOME || '/home/user';
const HTML = path.join(__dirname, 'index.html');

// The time that a command of the interface is given.
//
// The commands are of two kinds: the ones that answer in a moment
// (the health of the machine, the version of a tool) and the ones that
// build something (the services of the infrastructure, the restore of
// a backup). The second kind was given the bound of the first kind —
// five seconds — and the command was killed while it was working, and
// the person of the machine was told that it was done.
const COMMAND_TIMEOUT_SHORT = 15000;
const COMMAND_TIMEOUT_LONG = 180000;

function run(cmd, timeout) {
  // Whitelist of allowed commands
  const allowed = ['dev', 'docker', 'ollama', 'curl', 'ss', 'which', 'setup.sh'];
  const parts = cmd.split(/\s+/);
  if (!parts.length || !allowed.includes(parts[0])) return null;
  // Validate all parts contain only safe characters
  if (!parts.every(p => /^[a-zA-Z0-9._\-\/\:]+$/.test(p))) return null;
  try {
    return execSync(cmd, {
      timeout: timeout || COMMAND_TIMEOUT_SHORT,
      encoding: 'utf-8',
      stdio: ['ignore', 'pipe', 'pipe'],
    }).trim();
  } catch { return null; }
}

// The command that is run in the background.
//
// The command of the interface is answered in a moment — the person
// of the machine is looking at the screen — so the commands that build
// something are run in the background, and the screen says that they
// were started.
function runBackground(cmd) {
  const allowed = ['dev', 'docker', 'ollama', 'bash', 'setup.sh'];
  const parts = cmd.split(/\s+/);
  if (!parts.length || !allowed.includes(parts[0])) return null;
  if (!parts.every(p => /^[a-zA-Z0-9._\-\/\:]+$/.test(p))) return null;
  try {
    // The parts are the arguments of the program, and not one string:
    // a command that is one string with spaces in it is a program with
    // a very long name, and it does not run.
    require('child_process').spawn(parts[0], parts.slice(1), {
      detached: true,
      stdio: 'ignore',
    }).unref();
    return true;
  } catch { return null; }
}

function json(res, data) {
  res.writeHead(200, { 'Content-Type': 'application/json' });
  res.end(JSON.stringify(data));
}

// ── The registry of the machine ─────────────────────────────────────────────
//
// The panel reads the registry of the machine: the tasks of the work, the
// incidents, the lessons and the checklist. The files are the truth, and
// the panel reads them directly — the panel is a window on the machine,
// not a second copy of the truth.
//
// The tree of the project is found by walking up from the panel: the
// panel is a program of the project, and the registry belongs to it.
function projectRoot() {
  let dir = path.resolve(__dirname, '..', '..');
  for (let i = 0; i < 6; i++) {
    if (fs.existsSync(path.join(dir, 'contracts', 'task.schema.json'))) return dir;
    const parent = path.dirname(dir);
    if (parent === dir) break;
    dir = parent;
  }
  return path.resolve(__dirname, '..', '..');
}

function readJsonl(file) {
  try {
    return fs.readFileSync(file, 'utf8')
      .split('\n')
      .map((line) => line.trim())
      .filter((line) => line.length > 0)
      .map((line) => { try { return JSON.parse(line); } catch (e) { return null; } })
      .filter((row) => row);
  } catch (e) {
    return [];
  }
}

function readAipdlcTasks() {
  return readJsonl(path.join(projectRoot(), 'knowledge', 'tasks.jsonl'));
}

// The requirements of the machine.
//
// The requirement is the intent of the work, in the words of the person,
// and it carries the criteria that say what "done" means. The person of
// the machine reads the requirement and sees what was asked for.
function readAipdlcRequirements() {
  return readJsonl(path.join(projectRoot(), 'knowledge', 'requirements.jsonl'));
}

// The evidence of the work.
//
// The evidence is what was collected and how much it is worth: the
// answer of a check that ran is verified, the word of a person is
// claimed, and a check that was needed and did not run is unverified.
function readAipdlcEvidence() {
  return readJsonl(path.join(projectRoot(), 'knowledge', 'evidence.jsonl'));
}

// The decisions of the people of the machine.
//
// The approval is the last step of the cycle and the only one that a
// person alone can do.
function readAipdlcApprovals() {
  return readJsonl(path.join(projectRoot(), 'knowledge', 'approvals.jsonl'));
}

// The pull requests of the work.
//
// The pull request is what the work leaves the machine with: the branch,
// the commit and the body that a person reads.
function readAipdlcPullRequests() {
  return readJsonl(path.join(projectRoot(), 'knowledge', 'pull-requests.jsonl'));
}

// The releases of the machine.
//
// A release is a task: the same work of the machine as everything else.
// What is different is that it carries what goes out into the world, and
// that what goes out can be taken back.
function readAipdlcReleases() {
  return readJsonl(path.join(projectRoot(), 'knowledge', 'releases.jsonl'));
}

// The work that is running now.
//
// The person of the machine must be able to stop the work at any moment:
// a work that runs for an hour and is not the work the person wants is a
// work that costs an hour. The panel says what is running.
function readAipdlcRunning() {
  const runs = readJsonl(path.join(projectRoot(), 'knowledge', 'runs.jsonl'));
  const out = [];
  for (const run of runs) {
    if (!run.workspace) continue;
    const pidFile = path.join(run.workspace, '.aipdlc-run.pid');
    if (!fs.existsSync(pidFile)) continue;
    out.push({
      task_ref: run.task_ref,
      run_ref: run.id,
      attempt: run.attempt,
      started_at: run.started_at,
      workspace: run.workspace,
    });
  }
  return out;
}

// The tasks of the cluster.
//
// The work is one work, and the cluster holds a part of it. The person
// of the machine has to see both — otherwise the person does not know
// that the work they planned is waiting in the cluster.
function readAipdlcClusterTasks() {
  const kubectl = process.env.AIPDLC_KUBECTL || 'kubectl';
  const namespace = process.env.AIPDLC_NAMESPACE || 'aipdlc';
  const args = [];
  const context = process.env.AIPDLC_KIND_CONTEXT;
  if (context) args.push('--context', context);
  args.push('get', 'tasks', '-n', namespace, '-o', 'json');

  try {
    const raw = execFileSync(kubectl, args, { encoding: 'utf8', timeout: 10000 });
    const list = JSON.parse(raw);
    return (list.items || []).map((item) => {
      const spec = item.spec || {};
      const status = item.status || {};
      return {
        id: (item.metadata && item.metadata.name) || '',
        title: spec.title || '',
        description: spec.description || '',
        priority: spec.priority || 0,
        status: status.phase || '',
        owner: spec.owner || '',
        depends_on: spec.dependsOn || [],
        acceptance: spec.acceptance || [],
        checks: spec.checks || [],
        artifacts: spec.artifacts || [],
        // The place of the task in the order of the work, the walls it
        // waits for and the forecast of its time.
        position: status.position || 0,
        waits_for: status.waitsFor || [],
        forecast_seconds: status.forecastSeconds || 0,
        in_cluster: true,
      };
    });
  } catch (e) {
    return [];
  }
}

function readAipdlcIncidents() {
  return readJsonl(path.join(projectRoot(), 'knowledge', 'incidents.jsonl'));
}

function readAipdlcLessons() {
  const root = projectRoot();
  const confirmed = readJsonl(path.join(root, 'knowledge', 'entries.jsonl'));
  const candidates = readJsonl(path.join(root, 'knowledge', 'candidates.jsonl'));
  return { confirmed, candidates };
}

// The lessons of the cluster.
//
// The memory is one memory, and the cluster holds a part of it. The
// person of the machine has to see both: a lesson that a person
// confirmed in the cluster is a lesson of the machine, and a panel that
// does not show it makes the person think it is not there.
function readAipdlcClusterLessons() {
  const kubectl = process.env.AIPDLC_KUBECTL || 'kubectl';
  const namespace = process.env.AIPDLC_NAMESPACE || 'aipdlc';
  const args = [];
  const context = process.env.AIPDLC_KIND_CONTEXT;
  if (context) args.push('--context', context);
  args.push('get', 'lessons', '-n', namespace, '-o', 'json');

  try {
    const raw = execFileSync(kubectl, args, { encoding: 'utf8', timeout: 10000 });
    const list = JSON.parse(raw);
    return (list.items || []).map((item) => ({
      id: item.metadata && item.metadata.name,
      title: (item.spec && item.spec.title) || '',
      lesson: (item.spec && item.spec.lesson) || '',
      status: (item.status && item.status.phase) || 'candidate',
      approved_by: (item.status && item.status.approvedBy) || '',
      rules: (item.spec && item.spec.rules) || [],
      script: (item.spec && item.spec.script) || '',
      in_cluster: true,
    }));
  } catch (e) {
    // The cluster that is not there is not a failure: the panel shows
    // the memory of the machine and says nothing about the cluster.
    return [];
  }
}

// runLessonDecision confirms a lesson, or refuses it.
//
// The registry of the machine is changed by the tool of the registry,
// and not by the panel: the tool checks the answer, and the panel only
// shows it. The person who decides is named in the answer — a lesson
// that nobody confirmed is a guess.
function runLessonDecision(id, decision, who) {
  const root = projectRoot();
  const tool = path.join(root, 'scripts', 'aipdlc.py');
  if (!fs.existsSync(tool)) {
    return { ok: false, error: 'the tool of the registry is not there' };
  }

  const args = [tool, 'lesson', decision, id, '--by', who];
  const result = spawnSync('python3', args, { cwd: root, encoding: 'utf8' });

  if (result.error) {
    return { ok: false, error: String(result.error.message || result.error) };
  }
  if (result.status !== 0) {
    const message = (result.stderr || result.stdout || '').trim();
    return { ok: false, error: message || 'the registry did not take the decision' };
  }
  return { ok: true, id, decision, who };
}

function readAipdlcChecklist() {
  try {
    const file = path.join(projectRoot(), 'knowledge', 'rules', 'default.checklist.json');
    return JSON.parse(fs.readFileSync(file, 'utf8'));
  } catch (e) {
    return { name: 'default', version: 0, items: [] };
  }
}

// Where the machine is: the criteria of readiness and their state.
//
// The person of the machine asks "where are we now" more than once a
// week, and the answer must not be in the head of the person and in the
// prose of the documentation, where the two drift apart.
//
// The criteria live in one place — the specification of the system — and
// the state of each is read out of the work of the machine: a criterion
// is closed when its task is done, and a task is done when it is done.
function readAipdlcWhereabouts() {
  const root = projectRoot();
  const spec = path.join(root, 'docs', 'requirements', 'aipdlc-requirements.md');
  const criteria = [];
  let text = '';
  try {
    text = fs.readFileSync(spec, 'utf8');
  } catch (e) {
    return { criteria: [], tasks: {}, total: 0, done: 0 };
  }

  // The table of the criteria is the row that starts with "| C".
  //
  // The row says the criterion, the requirement that carries it, the
  // check that proves it, and whether it holds. The state is read out
  // of the row, and the row is the only place that is written twice —
  // a state that is written in two places is a state that drifts.
  const lines = text.split('\n');
  for (const line of lines) {
    if (!/^\|\s*C\d+\s\|/.test(line)) continue;
    const cells = line.split('|').map((c) => c.trim()).filter((c) => c.length);
    if (cells.length < 5) continue;
    const id = cells[0].replace('**', '').trim();
    criteria.push({
      id,
      title: cells[1].replace(/\*\*/g, '').trim(),
      requirement: cells[2].replace(/\*\*/g, '').trim(),
      check: cells[3].replace(/\*\*/g, '').trim(),
      holds: /holds/i.test(cells[4]),
    });
  }

  // The tasks of the machine: which criterion each task serves.
  const tasks = {};
  try {
    const file = path.join(root, 'knowledge', 'tasks.jsonl');
    const lines = fs.readFileSync(file, 'utf8').split('\n');
    for (const line of lines) {
      if (!line.trim()) continue;
      let task;
      try { task = JSON.parse(line); } catch (e) { continue; }
      if (!task || !task.id) continue;
      const wave = (task.id.match(/^T-W(\d+)/) || [])[1];
      if (!wave) continue;
      tasks[task.id] = {
        wave: `W${wave}`,
        status: task.status || 'proposed',
        title: task.title || '',
      };
    }
  } catch (e) {
    // The registry is not there — the machine has no tasks yet.
  }

  const done = criteria.filter((c) => c.holds).length;
  return { criteria, tasks, total: criteria.length, done };
}

// The order of the work.
//
// The panel does not build the order itself: the core of the system
// builds it, and the panel asks the core. The panel shows what the core
// says, so the panel and the console cannot disagree.
function readAipdlcPlan() {
  const root = projectRoot();
  try {
    // The environment of the core is the environment of the machine: the
    // command line of the cluster is told to the core the same way it
    // is told to the person — otherwise the panel shows the plan of the
    // machine and hides the work of the cluster.
    const result = require('child_process').spawnSync(
      path.join(root, 'core', 'bin', 'aipdlc'), ['plan', '--json'],
      {
        cwd: root,
        encoding: 'utf8',
        timeout: 20000,
        env: Object.assign({}, process.env, {
          AIPDLC_KUBECTL: process.env.AIPDLC_KUBECTL || 'kubectl',
          AIPDLC_NAMESPACE: process.env.AIPDLC_NAMESPACE || 'aipdlc',
        }),
      });
    if (result.status === 0 && result.stdout) {
      return JSON.parse(result.stdout);
    }
  } catch (e) {
    // The core may not be built yet — the panel says that it does not
    // know the order, and it does not make an order up.
  }
  return { positions: [], total: 0, complete: false, cycles: [], unavailable: true };
}

function readOpencodeConfig() {
  try {
    let raw = fs.readFileSync(path.join(HOME, '.config/opencode/opencode.json'), 'utf-8');
    // Strip // comments (but not URLs containing //)
    raw = raw.replace(/(?<!:)\/\/.*$/gm, '');
    // Strip /* */ comments
    raw = raw.replace(/\/\*[\s\S]*?\*\//g, '');
    return JSON.parse(raw);
  } catch { return null; }
}

function writeOpencodeConfig(cfg) {
  const p = path.join(HOME, '.config/opencode/opencode.json');
  const bak = path.join(HOME, '.config/opencode/opencode.json.bak');
  try { fs.copyFileSync(p, bak); } catch {}
  fs.writeFileSync(p, JSON.stringify(cfg, null, 2));
}

function ollamaModels() {
  try { const out = execSync('ollama list', { timeout: 5000, encoding: 'utf-8' }).trim();
    return out.split('\n').slice(1).map(l=>{const m=l.match(/^(\S+)\s+\S+\s+([\d.]+\s*\w+)/); return m?{name:m[1],size:m[2]}:null}).filter(Boolean);
  } catch { return []; }
}

function memoryLayerStatus() {
  let ml = { running: false, version: '', embedProxy: false };
  try { const r = execSync('curl -s http://localhost:61001/', { timeout: 3000, encoding: 'utf-8' });
    const d = JSON.parse(r); ml.running = true; ml.version = d.version || '';
  } catch {}
  ml.embedProxy = checkPort(61051);
  ml.qdrant = checkPort(6333);
  ml.redis = checkPort(6379);
  return ml;
}

function readSetupConfig() {
  const conf = path.join(HOME, '.config/opencode-setup/setup.conf');
  let cfg = {};
  try {
    fs.readFileSync(conf, 'utf-8').split('\n').forEach(l => {
      const m = l.match(/^(\w+)\s*=\s*"?([^"#\n\r]+)"?/);
      if (m) cfg[m[1]] = m[2].trim();
    });
  } catch {}
  return cfg;
}

function readTaskProfiles() {
  try { return JSON.parse(fs.readFileSync(path.join(HOME, '.config/opencode/model-router/task-profiles.json'), 'utf-8')); }
  catch { return {}; }
}

function checkPort(port) {
  // Validate port is a number to prevent injection
  const portNum = parseInt(port, 10);
  if (isNaN(portNum) || portNum < 1 || portNum > 65535) return false;
  try { execFileSync('ss', ['-tlnp'], { stdio: 'pipe' }); return true; } catch { return false; }
}

function checkBin(name) {
  // Validate name contains only safe characters
  if (!/^[a-zA-Z0-9._-]+$/.test(name)) return false;
  try { execFileSync('which', [name], { stdio: 'pipe' }); return true; } catch { return false; }
}

// checkMcp says whether an MCP server can actually start.
//
// The name of the server is not the name of the program. A server may be
// launched through "uvx" with the program as an argument, or through an
// absolute path, and looking for a program with the name of the server
// said "missing" for servers that were running.
// machineProblems asks the program that finds the problems of the
// machine.
//
// The program is the one that the panel of the terminal uses too, so
// the two panels cannot disagree about what is wrong with the machine.
function machineProblems() {
  try {
    const script = path.join(__dirname, '..', '..', 'scripts', 'machine-problems.sh');
    if (!fs.existsSync(script)) return [];
    const out = execSync(`bash "${script}" --json 2>/dev/null`, {
      encoding: 'utf-8',
      timeout: 30000,
      maxBuffer: 1024 * 1024,
    });
    const parsed = JSON.parse(out);
    return Array.isArray(parsed.problems) ? parsed.problems : [];
  } catch (e) {
    return [];
  }
}

function checkMcp(server) {
  if (!server || typeof server !== 'object') return false;
  const command = server.command;
  if (typeof command === 'string') return checkBin(command);
  if (!Array.isArray(command) || command.length === 0) return false;
  const program = command[0];
  if (typeof program !== 'string') return false;
  // An absolute path is used as it is.
  if (program.includes('/')) {
    try { execFileSync('test', ['-x', program], { stdio: 'pipe' }); return true; } catch { return false; }
  }
  return checkBin(program);
}

const server = http.createServer((req, res) => {
  if (req.url === '/' || req.url === '/index.html') {
    res.writeHead(200, { 'Content-Type': 'text/html' });
    res.end(fs.readFileSync(HTML));
    return;
  }

  const api = req.url.replace('/api', '');

  if (api === '/action' && req.method === 'POST') {
    let body = '';
    req.on('data',c=>body+=c);
    req.on('end',()=>{
      let act; try{act=JSON.parse(body)}catch{act={}};
      const a=act.action||'', target=act.target||'';
      // Validate target contains only safe characters
      const safeTarget = /^[a-zA-Z0-9._\-]+$/.test(target) ? target : '';
      let result={ok:true,message:'Done'};
      try{
        if(a==='health'){run('dev health > /dev/null 2>&1 &');result.message='Health check started'}
        else if(a==='regen-config'){
          runBackground('bash setup.sh --fix-config');
          result.message='The configuration of the agent is being written';
          result.refresh=true;
        }
        else if(a==='restart-mcps'){result.message='MCP reload on next opencode start'}
        else if(a==='infra-up-all'){runBackground('dev infra up');result.message='Starting all services'}
        else if(a==='infra-down-all'){runBackground('dev infra down');result.message='Stopping all services'}
        else if(a==='infra-start'){if(safeTarget){run('dev infra up '+safeTarget);result.refresh=true;result.message='Starting '+safeTarget}else{result={ok:false,message:'Invalid target'}}}
        else if(a==='infra-stop'){if(safeTarget){run('docker stop opencode-'+safeTarget.toLowerCase());result.refresh=true;result.message='Stopping '+safeTarget}else{result={ok:false,message:'Invalid target'}}}
        else if(a==='infra-restart'){if(safeTarget){run('docker restart opencode-'+safeTarget.toLowerCase());result.refresh=true;result.message='Restarting '+safeTarget}else{result={ok:false,message:'Invalid target'}}}
        else if(a==='restore-backup'){if(safeTarget){run('dev backup restore '+safeTarget);result.message='Restored from '+safeTarget}else{result={ok:false,message:'Invalid target'}}}
        else if(a==='pull-model'){if(safeTarget){run('ollama pull '+safeTarget+' > /dev/null 2>&1 &');result.message='Pulling model '+safeTarget+' (background)';result.refresh=true}else{result={ok:false,message:'Invalid target'}}}
        else if(a==='remove-model'){if(safeTarget){run('ollama rm '+safeTarget);result.message='Removed model '+safeTarget;result.refresh=true}else{result={ok:false,message:'Invalid target'}}}
        else if(a==='switch-model'){if(safeTarget){const cfg=readOpencodeConfig();if(cfg){cfg.model=safeTarget;writeOpencodeConfig(cfg);result.message='Switched to '+safeTarget;result.refresh=true}else{result={ok:false,message:'Config not found'}}}else{result={ok:false,message:'Invalid target'}}}
        else if(a==='toggle-external-obs'){const conf=path.join(HOME,'.config/opencode-setup/setup.conf');let content='';try{content=fs.readFileSync(conf,'utf-8')}catch{}if(content.includes('EXTERNAL_OBSERVABILITY=true')){content=content.replace('EXTERNAL_OBSERVABILITY=true','EXTERNAL_OBSERVABILITY=false');result.message='External observability DISABLED'}else if(content.includes('EXTERNAL_OBSERVABILITY=false')){content=content.replace('EXTERNAL_OBSERVABILITY=false','EXTERNAL_OBSERVABILITY=true');result.message='External observability ENABLED'}else{content+='\nEXTERNAL_OBSERVABILITY=true\n';result.message='External observability ENABLED'}try{fs.writeFileSync(conf,content)}catch{}}
        else{result={ok:false,message:'Unknown: '+a}}
      }catch(e){result={ok:false,message:e.message}}
      res.writeHead(200,{'Content-Type':'application/json'});
      res.end(JSON.stringify(result));
    });
    return;
  }

  if (api === '/version') {
    // The version of the project is the version of the file of the
    // package of the project, and it is read from there.
    //
    // The panel used to carry the version of the day in the panel
    // itself: the panel said "v3.2.0" on a machine that ran the
    // sixteenth version, and the person of the machine read the panel
    // and thought that the machine was old.
    let version = '';
    try {
      const pkg = path.join(__dirname, '..', '..', 'package.json');
      version = (JSON.parse(fs.readFileSync(pkg, 'utf8')) || {}).version || '';
    } catch (e) {
      version = '';
    }
    json(res, { version });
    return;
  }

  // ── The system of the machine: the work and the lessons ──────────────────
  //
  // The panel reads the same registry that the core reads, and the same
  // program that builds the plan. The panel is a window on the machine,
  // not a second copy of the truth.
  if (api === '/aipdlc/tasks') {
    json(res, {
      tasks: readAipdlcTasks(),
      cluster: readAipdlcClusterTasks(),
    });
    return;
  }

  if (api === '/aipdlc/plan') {
    json(res, { plan: readAipdlcPlan() });
    return;
  }

  if (api === '/aipdlc/incidents') {
    json(res, { incidents: readAipdlcIncidents() });
    return;
  }

  if (api === '/aipdlc/lessons') {
    json(res, {
      lessons: readAipdlcLessons(),
      cluster: readAipdlcClusterLessons(),
    });
    return;
  }

  if (api === '/aipdlc/checklist') {
    json(res, { checklist: readAipdlcChecklist() });
    return;
  }

  // Where the machine is.
  //
  // The criteria of readiness and the state of each, read out of the
  // specification of the system and the registry of the work. The panel
  // does not count what is done — the criteria say what is done.
  // The cycle of the work: the requirement, the evidence and the
  // decisions of the people.
  //
  // The panel is a window on the machine, and the cycle is the thing
  // the machine is about. The requirement says what was wanted, the
  // evidence says what was found, and the approval says who accepted
  // it.
  // The measure of the work.
  //
  // The system that makes the work must say whether the work was worth
  // making. The panel says it, and it says it when the answer is "the
  // machine did not pay" — a panel that only reports success reports
  // nothing.
  if (api === '/aipdlc/measure') {
    const out = execFileSync(process.execPath, [
      path.join(projectRoot(), 'core', 'bin', 'aipdlc'), 'measure', '--json',
    ], { encoding: 'utf8', timeout: 15000, cwd: projectRoot() });
    json(res, JSON.parse(out));
    return;
  }

  if (api === '/aipdlc/cycle') {
    json(res, {
      requirements: readAipdlcRequirements(),
      evidence: readAipdlcEvidence(),
      approvals: readAipdlcApprovals(),
      pullRequests: readAipdlcPullRequests(),
      running: readAipdlcRunning(),
      releases: readAipdlcReleases(),
    });
    return;
  }

  if (api === '/aipdlc/whereabouts') {
    json(res, readAipdlcWhereabouts());
    return;
  }

  // The person confirms a lesson, or refuses it.
  //
  // The panel does not write the registry itself: the tool of the
  // registry does it, and the tool checks the answer. A panel that
  // writes the registry directly is a second way to change the memory
  // of the machine, and the second way does not check anything.
  if (api === '/aipdlc/lesson' && req.method === 'POST') {
    let body = '';
    req.on('data', (chunk) => { body += chunk; });
    req.on('end', () => {
      let payload = {};
      try {
        payload = body ? JSON.parse(body) : {};
      } catch (e) {
        json(res, { ok: false, error: 'the answer of the panel is not JSON' });
        return;
      }

      const id = String(payload.id || '').trim();
      const decision = String(payload.decision || '').trim();
      const who = String(payload.who || '').trim();

      if (!id) {
        json(res, { ok: false, error: 'the lesson is not named' });
        return;
      }
      if (decision !== 'approve' && decision !== 'reject') {
        json(res, { ok: false, error: 'the decision is approve or reject' });
        return;
      }
      if (!who) {
        // A lesson is confirmed by a person, and the person is named.
        json(res, { ok: false, error: 'the person who decides is not named' });
        return;
      }

      const result = runLessonDecision(id, decision, who);
      json(res, result);
    });
    return;
  }

  if (api === '/status') {
    const cfg = readOpencodeConfig();
    const mcpList = cfg && cfg.mcp ? Object.keys(cfg.mcp).filter(k => cfg.mcp[k].enabled !== false) : [];
    const lspList = cfg && cfg.lsp ? Object.keys(cfg.lsp) : [];
    let mcpOk=0,mcpMiss=0,lspOk=0,lspMiss=0;
    // The servers that are turned off and the servers that live outside
    // the machine are not counted as missing: the person of the machine
    // turned them off, or they need a key that is not there.
    const mcpEntries = [];
    if (cfg) Object.entries(cfg.mcp||{}).forEach(([name,server])=>{
      if (server && server.enabled === false) return;
      if (server && (server.type === 'remote' || server.url)) return;
      mcpEntries.push([name,server]);
    });
    mcpEntries.forEach(([name,server])=>{checkMcp(server)?mcpOk++:mcpMiss++});
    // The language servers are checked the way the MCP servers are: by
    // the program that is actually run, not by the name of the server.
    const lspEntries = cfg ? Object.entries(cfg.lsp||{}) : [];
    lspEntries.forEach(([name,server])=>{checkMcp(server)?lspOk++:lspMiss++});
    // The configuration may not be there yet.
    //
    // A machine that has never run the installer has no configuration, and
    // the panel is what a person opens first to find that out. Reading a
    // field of a configuration that does not exist ended the server, so
    // the panel could not even say so.
    const grafanaPort = parseInt((cfg || {}).GRAFANA_PORT) || 3001;
    const infraList = [['ChromaDB',8000],['PostgreSQL',5432],['Qdrant',6333],['Redis',6379],['MemoryLayer',61001],['Prometheus',9090],['Grafana',grafanaPort]];
    let infraOk=0,infraMiss=0;
    infraList.forEach(([n,p])=>{checkPort(p)?infraOk++:infraMiss++});
    // What is wrong, and what to do about it.
    //
    // The panel is what a person opens first when something does not
    // work, and the panel said only how many servers were ready — the
    // person knew that two were missing and did not know which two,
    // and what to run to make them come.
    //
    // Every problem carries the command that fixes it, so the panel is
    // not a report about the machine but a way to repair it.
    // The problems of the machine are read from the program that
    // finds them.
    //
    // The program is the one that both panels use — the panel of the
    // web and the panel of the terminal — so the two of them cannot
    // disagree about what is wrong with the machine.
    const problems = machineProblems();
    json(res, {
      problems,
      // The routes of the machine are the providers of the
      // configuration and the plans of the providers.
      //
      // A plan is a route of a provider that is not a section of its
      // own: "minimax-coding-plan" is the prepaid plan of the provider
      // "minimax", and the agent calls it without a section. The panel
      // counted the sections and said that the machine has one
      // provider, while the agent has two routes.
      providers: cfg
        ? new Set([
            ...Object.keys(cfg.provider || {}),
            ...((cfg.enabled_providers || []).map((name) => String(name).split('-coding-plan')[0])),
          ]).size
        : 0,
      mcp_ok: mcpOk, mcp_miss: mcpMiss,
      lsp_ok: lspOk, lsp_miss: lspMiss,
      plugins: cfg ? (cfg.plugin||[]).length : 0,
      infra_ok: infraOk, infra_miss: infraMiss,
      // The router of the models is on the machine when its directory
      // is there. The check used to look at a field of the
      // configuration that the configuration does not carry, and the
      // dashboard said that the machine has no router while the
      // machine has one.
      model_router: fs.existsSync(path.join(HOME, '.config', 'opencode', 'model-router')),
      config: cfg ? { model: cfg.model, small_model: cfg.small_model, providers: Object.keys(cfg.provider||{}).length, mcps: Object.keys(cfg.mcp||{}).length, lsps: Object.keys(cfg.lsp||{}).length } : null,
    });
    return;
  }

  if (api === '/providers') {
    const secrets = path.join(HOME, '.config/opencode/secrets.env');
    let keys = {};
    try { fs.readFileSync(secrets,'utf-8').split('\n').forEach(l=>{const m=l.match(/^(\w+)=(.+)/);if(m)keys[m[1]]=m[2]}); } catch {}
    const providers = [
      ['DeepSeek','DEEPSEEK_API_KEY','https://api.deepseek.com/v1/models',true],
      ['z.ai GLM','ZAI_API_KEY','https://api.z.ai/api/paas/v4/models',true],
      ['OpenRouter','OPENROUTER_API_KEY','https://openrouter.ai/api/v1/models',true],
      ['OpenAI','OPENAI_API_KEY','https://api.openai.com/v1/models',false],
      ['Anthropic','ANTHROPIC_API_KEY','https://api.anthropic.com/v1/models',false],
      ['Google','GOOGLE_API_KEY','https://generativelanguage.googleapis.com/v1beta/models',true],
      ['xAI','XAI_API_KEY','https://api.x.ai/v1/models',false],
      ['MiniMax','MINIMAX_API_KEY','https://api.minimax.io/v1/models',false],
      ['Alibaba','ALIBABA_API_KEY','https://dashscope.aliyuncs.com/compatible-mode/v1/models',true],
      ['Groq','GROQ_API_KEY','https://api.groq.com/openai/v1/models',true],
      ['Together','TOGETHER_API_KEY','https://api.together.xyz/v1/models',true],
      ['Mistral','MISTRAL_API_KEY','https://api.mistral.ai/v1/models',false],
      ['Cohere','COHERE_API_KEY','https://api.cohere.com/v1/models',true],
      ['DeepInfra','DEEPINFRA_API_KEY','https://api.deepinfra.com/v1/openai/models',true],
      ['Perplexity','PERPLEXITY_API_KEY','https://api.perplexity.ai/models',false],
      ['Ollama',null,null,true],
      ['LiteLLM',null,null,true],
      ['vLLM',null,null,true],
      ['SGLang',null,null,true],
    ];
    const result = providers.map(([name,keyEnv,url,free])=>{
      const hasKey = keyEnv ? !!keys[keyEnv] : true;
      return { name, status: hasKey, models: hasKey?'?':0, free };
    });
    json(res, { providers: result });
    return;
  }

  if (api === '/models') {
    const profiles = readTaskProfiles();
    const result = Object.entries(profiles).map(([task,p])=>({ task, model: p.model, description: p.description }));
    json(res, { profiles: result });
    return;
  }

  if (api === '/mcp') {
    const cfg = readOpencodeConfig();
    const mcps = cfg ? Object.entries(cfg.mcp||{}).map(([name,v])=>{
      const cmd = v.command && v.command[0] ? v.command[0] : '';
      const installed = checkBin(path.basename(cmd)) || fs.existsSync(cmd);
      return { name, installed, command: cmd };
    }) : [];
    json(res, { servers: mcps });
    return;
  }

  if (api === '/lsp') {
    const cfg = readOpencodeConfig();
    const lsps = cfg ? Object.entries(cfg.lsp||{}).map(([name,v])=>{
      const cmd = v.command && v.command[0] ? v.command[0] : '';
      let installed = false; try { if(/^[a-zA-Z0-9._-]+$/.test(cmd)){execFileSync('which',[cmd],{stdio:'pipe'});installed=true;} } catch {}
      const exts = (v.extensions||[]).join(', ');
      return { name, installed, languages: exts };
    }) : [];
    json(res, { servers: lsps });
    return;
  }

  if (api === '/infra') {
    const cfg = readSetupConfig();
    const services = [
      ['ChromaDB', parseInt((cfg||{}).CHROMADB_PORT) || 8000],
      ['MemoryLayer', parseInt((cfg||{}).MEMORYLAYER_PORT) || 61001],
      ['PostgreSQL', parseInt((cfg||{}).POSTGRES_PORT) || 5432],
      ['Qdrant', parseInt((cfg||{}).QDRANT_PORT) || 6333],
      ['Redis', parseInt((cfg||{}).REDIS_PORT) || 6379],
      ['Prometheus', parseInt((cfg||{}).PROMETHEUS_PORT) || 9090],
      ['Grafana', parseInt((cfg||{}).GRAFANA_PORT) || 3001],
      ['SearXNG', parseInt((cfg||{}).SEARXNG_PORT) || 8888],
      ['Ollama', parseInt((cfg||{}).OLLAMA_PORT) || 11434],
    ];
    const result = services.map(([name,port])=>({name,port,running:checkPort(port)}));
    json(res, { services: result });
    return;
  }

  if (api === '/isolated') {
    const conf = path.join(HOME, '.config/opencode-setup/setup.conf');
    let enabled = false;
    try { fs.readFileSync(conf,'utf-8').split('\n').forEach(l=>{if(l.match(/^ISOLATED_CIRCUIT=true/))enabled=true}); } catch {}
    const backends = [['Ollama',11434],['LiteLLM',4000],['vLLM',8000],['SGLang',30000]].map(([n,p])=>({name:n,port:p,running:checkPort(p)}));
    json(res, { enabled, backends });
    return;
  }

  if (api === '/isolated/toggle' && req.method === 'POST') {
    const conf = path.join(HOME, '.config/opencode-setup/setup.conf');
    try {
      let content = fs.readFileSync(conf,'utf-8');
      if (content.match(/ISOLATED_CIRCUIT\s*=\s*true/)) {
        content = content.replace(/ISOLATED_CIRCUIT\s*=\s*true/, 'ISOLATED_CIRCUIT=false');
      } else if (content.match(/ISOLATED_CIRCUIT\s*=\s*false/)) {
        content = content.replace(/ISOLATED_CIRCUIT\s*=\s*false/, 'ISOLATED_CIRCUIT=true');
      } else if (content.includes('ISOLATED_CIRCUIT=')) {
        content = content.replace(/ISOLATED_CIRCUIT=.*/, 'ISOLATED_CIRCUIT=true');
      } else {
        content += '\nISOLATED_CIRCUIT=true';
      }
      fs.writeFileSync(conf, content);
    } catch {}
    json(res, { ok: true });
    return;
  }

  if (api === '/backups') {
    const dir = path.join(HOME, '.config/opencode-setup/backups');
    let backups = [];
    try { backups = fs.readdirSync(dir).filter(f=>f.endsWith('.tar.gz')).map(f=>{
      const stat = fs.statSync(path.join(dir,f));
      return { file: f, size: `${(stat.size/1024).toFixed(0)}KB`, date: stat.mtime.toISOString().split('T')[0] };
    }); } catch {}
    json(res, { backups });
    return;
  }

  if (api === '/backup/create' && req.method === 'POST') {
    run('dev backup create');
    json(res, { ok: true });
    return;
  }

  // --- The budget: what has been spent, and whether the next call may happen ---
  //
  // A budget that is only reported is not a limit. The panel shows what
  // the limit is and whether the next call would happen, so the question
  // is answered before the money is spent and not after.
  if (api === '/budget') {
    const registry = path.join(__dirname, '..', '..', 'src', 'data', 'routing.json');
    let budget = null, spent = 0, ratio = null;
    try {
      const routing = JSON.parse(fs.readFileSync(registry, 'utf-8'));
      const budgets = (routing.cost_policy || {}).monthly_budgets || {};
      budget = budgets.deepseek || null;
    } catch {}
    // The spend comes from the token tracker, which records every call.
    const tracker = path.join(HOME, '.config/opencode/logs/token-tracker/tokens.jsonl');
    try {
      const lines = fs.readFileSync(tracker, 'utf-8').split('\n');
      for (const line of lines) {
        if (!line.trim()) continue;
        try {
          const record = JSON.parse(line);
          if (record.provider === 'deepseek') spent += Number(record.cost) || 0;
        } catch {}
      }
    } catch {}
    if (budget) ratio = spent / budget;
    json(res, {
      provider: 'deepseek',
      budget: budget,
      spent: Number(spent.toFixed(6)),
      ratio: ratio === null ? null : Number(ratio.toFixed(4)),
      allowed: budget === null || spent < budget,
    });
    return;
  }

  // --- The trace: what the agent decided and what it did ---
  //
  // The complaint this answers is "the agent is a black box". The panel
  // shows the recent sessions with the model and the cost, so the
  // question can be asked from the same place everything else is.
  if (api === '/trace') {
    const tracker = path.join(HOME, '.config/opencode/logs/token-tracker/tokens.jsonl');
    const sessions = path.join(HOME, '.config/opencode/logs/token-tracker/sessions.jsonl');
    const titles = {};
    try {
      for (const line of fs.readFileSync(sessions, 'utf-8').split('\n')) {
        if (!line.trim()) continue;
        try {
          const record = JSON.parse(line);
          if (record.sessionId) titles[record.sessionId] = record.title || '';
        } catch {}
      }
    } catch {}
    const bySession = {};
    try {
      for (const line of fs.readFileSync(tracker, 'utf-8').split('\n')) {
        if (!line.trim()) continue;
        try {
          const record = JSON.parse(line);
          const id = record.sessionId;
          if (!id) continue;
          if (!bySession[id]) {
            bySession[id] = { id, title: titles[id] || id, model: record.model, provider: record.provider, calls: 0, cost: 0, last: 0 };
          }
          bySession[id].calls += 1;
          bySession[id].cost += Number(record.cost) || 0;
          bySession[id].last = Math.max(bySession[id].last, Number(record._ts) || 0);
        } catch {}
      }
    } catch {}
    const list = Object.values(bySession).sort((a, b) => b.last - a.last).slice(0, 25)
      .map(s => ({ ...s, cost: Number(s.cost.toFixed(6)) }));
    json(res, { sessions: list });
    return;
  }

  // --- What each route can actually do ---
  //
  // The registry of capabilities is made of measurements taken on this
  // machine, and the panel shows them with the sample they came from:
  // a number from two sessions is not a measurement, and saying so is
  // part of the point.
  if (api === '/capabilities') {
    const registry = path.join(__dirname, '..', '..', 'src', 'data', 'model-capabilities.json');
    let models = [];
    try {
      const data = JSON.parse(fs.readFileSync(registry, 'utf-8'));
      models = Object.entries(data.models || {}).map(([name, entry]) => ({
        name,
        tool_calling: entry.tool_calling,
        tool_calls_per_call: entry.tool_calls_per_call,
        sessions_measured: entry.sessions_measured || 0,
        prepaid: !!entry.prepaid,
      }));
    } catch {}
    json(res, { models });
    return;
  }

  if (api === '/logs') {
    const logFile = path.join(HOME, '.cache/opencode-setup/setup.log');
    let logs = [];
    try { logs = fs.readFileSync(logFile,'utf-8').split('\n').slice(-50); } catch {}
    json(res, { logs });
    return;
  }

  // --- Model Management: POST /config-model (MUST be before GET) ---
  if (api === '/config-model' && req.method === 'POST') {
    let body = '';
    req.on('data',c=>body+=c);
    req.on('end',()=>{
      let act; try{act=JSON.parse(body)}catch{act={}};
      const cfg = readOpencodeConfig();
      if (!cfg) { json(res, { ok: false, message: 'Cannot read config' }); return; }
      if (act.model) cfg.model = act.model;
      if (act.small_model) cfg.small_model = act.small_model;
      try { writeOpencodeConfig(cfg); json(res, { ok: true, model: cfg.model, small_model: cfg.small_model }); }
      catch(e) { json(res, { ok: false, message: e.message }); }
    });
    return;
  }

  if (api === '/config-model') {
    const cfg = readOpencodeConfig();
    const models = ollamaModels();
    const providers = cfg ? Object.keys(cfg.provider||{}) : [];
    json(res, {
      model: cfg ? cfg.model : null,
      small_model: cfg ? cfg.small_model : null,
      local_models: models,
      providers: providers
    });
    return;
  }

  if (api === '/ollama-models') {
    const models = ollamaModels();
    json(res, { models });
    return;
  }

  if (api === '/memory-layer') {
    json(res, memoryLayerStatus());
    return;
  }

  if (api === '/grafana-config') {
    const cfg = readSetupConfig();
    const external = cfg.EXTERNAL_OBSERVABILITY === 'true';
    const grafanaPort = cfg.GRAFANA_PORT || '3001';
    const promPort = cfg.PROMETHEUS_PORT || '9090';
    const localRunning = checkPort(parseInt(grafanaPort));
    const url = external ? (cfg.EXTERNAL_GRAFANA_URL || `http://localhost:${grafanaPort}`) : `http://localhost:${grafanaPort}`;
    json(res, {
      external,
      url,
      localRunning,
      dashboards: [
        { uid: 'opencode-infra', name: 'Infrastructure Overview' },
        { uid: 'opencode-tokens', name: 'Agent Performance' }
      ]
    });
    return;
  }

  if (api === '/proxy-status') {
    const proxyUrl = process.env.OPENCODE_PROXY_URL || process.env.OPENCODE_GATEWAY_URL || '';
    const perProvider = {};
    for (const [key, val] of Object.entries(process.env)) {
      if (key.startsWith('OPENCODE_PROXY_') && key !== 'OPENCODE_PROXY_URL') {
        perProvider[key.replace('OPENCODE_PROXY_', '').toLowerCase()] = val;
      }
    }
    return json(res, {
      globalProxy: proxyUrl,
      perProvider,
      hasProxy: !!proxyUrl,
      gatewayMode: proxyUrl ? 'corporate' : 'direct'
    });
  }

  if (api === '/compliance-status') {
    const piiGuard = fs.existsSync(path.join(HOME, '.cache/opencode/audit.jsonl'));
    const governance = fs.existsSync(path.join(HOME, '.config/opencode/model-policy.json'));
    const auditTrail = fs.existsSync(path.join(HOME, '.cache/opencode/wal.jsonl'));
    return json(res, { piiGuard, governance, auditTrail });
  }

  res.writeHead(404);
  res.end('Not found');
});

server.listen(PORT, '127.0.0.1', () => {
  console.log(`OpenCode Manager running at http://localhost:${PORT}`);
});
