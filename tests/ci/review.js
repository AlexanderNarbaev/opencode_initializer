(async()=>{
  const ensure=(ok,why)=>{if(!ok)throw Error(why)};
  const change=(id,v)=>{const el=by(id);el.value=v;el.dispatchEvent(new Event('input',{bubbles:true}))};
  const submit=()=>{
    let download;
    const old=HTMLAnchorElement.prototype.click;
    const objectUrl=URL.createObjectURL;
    URL.createObjectURL=blob=>{download=blob;return 'blob:null/test'};
    HTMLAnchorElement.prototype.click=function(){ensure(this.download==='review.json','filename')};
    by('save').click();
    HTMLAnchorElement.prototype.click=old;URL.createObjectURL=objectUrl;return download;
  };
  const results={width:window.innerWidth};
  const emit=(id,s)=>{results[id]=s};
  try{
    ensure(document.documentElement.scrollWidth<=document.documentElement.clientWidth,'horizontal overflow');
    ensure(attempts.length===12&&Object.keys(data.reviews).length===12,'attempts');
    emit('blank',await submit().text());
    change('currency','eur');change('cost',3);change('value',8);change('defects',0);
    for(let i=0;i<12;i++){
      ensure(current===i,'next');
      const good=attempts[i].verified;
      ensure([...by('accepted').options].some(o=>o.value==='true')===good,'unverified approval');
      change('accepted',String(good));
      for(const k of numbers)if(!by(k).disabled)change(k,0);
      change('review_minutes',3);change('rework_minutes',2);change('hourly_cost',60);
      if(good)change('delivered_value',10);
      if(i===3){by('language').click();ensure(by('heading').textContent==='Change review','EN switch')}
      if(i<11)by('next').click();
    }
    ensure(by('currency').value==='EUR','currency');
    change('defects',-1);ensure(!submit(),'invalid cost');change('defects',0);
    const result=await submit().text();emit('reviewed',result);
    const loadFile=async(id,text)=>{
      const dt=new DataTransfer();dt.items.add(new File([text],'private.json',{type:'application/json'}));
      const field=by(id);field.files=dt.files;await field.onchange({target:field});
    };
    const edited=JSON.parse(result);edited.reviews[key(attempts[3],3)].accepted=true;
    await loadFile('review',JSON.stringify(edited));ensure(by('notice').textContent,'bad approval accepted');
    await loadFile('review',result);ensure(!by('notice').textContent&&by('review_minutes').value==='3','resume');
    const legacy=JSON.parse(result);
    delete legacy.reviews[key(attempts[0],0)].identity;
    await loadFile('review',JSON.stringify(legacy));ensure(by('notice').textContent,'legacy');
    const rows=sample.slice();
    [rows[1],rows[2]]=[rows[2],rows[1]];
    await loadFile('study',JSON.stringify({attempts:rows}));
    ensure(!by('notice').textContent&&attempts[1].context===sample[2].context,'swap');
    await loadFile('review',result);ensure(by('notice').textContent,'mixed reviews');
    await loadFile('study',JSON.stringify({attempts:[{...sample[0],answer:'edited'}]}));
    ensure(by('notice').textContent&&attempts.length===12,'digest mismatch');
    const example={...attempts[0],task:'<img src=x>',answer:'<b>unsafe</b>'};
    example.answer_sha256=await answerDigest(example.answer);
    await loadFile('study',JSON.stringify({attempts:[example]}));
    ensure(by('task').textContent.includes('<img src=x>')&&!by('task').querySelector('img')&&!by('answer').querySelector('b'),'markup');
    ensure(by('cmd').textContent.includes('--study'),'custom study');
    await loadFile('review',result);ensure(by('notice').textContent,'wrong study');
    emit('testVerdict','PASS')
  }catch(err){emit('testVerdict','FAIL '+err.message)}
  return results;
})();
