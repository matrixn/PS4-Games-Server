// SPDX-License-Identifier: GPL-2.0-only
'use strict';
const content=document.querySelector('#content'),heading=document.querySelector('#heading'),message=document.querySelector('#message');let csrf='';let feedURLs={};let savedIGDBSecret=false;
let uiLang=localStorage.getItem('ps4_ui_lang')||'en';
let uiDict={};
function t(key,fallback){return uiDict[key]||(window.playarrI18n?window.playarrI18n.t(key,fallback):fallback)||key}
async function loadLang(){
 if(window.playarrI18n){uiLang=await window.playarrI18n.detectIfUnset();}
 uiDict={};
 if(uiLang==='en'||uiLang==='ro'){
  try{const r=await fetch('/lang/'+encodeURIComponent(uiLang)+'.json');if(r.ok)uiDict=await r.json();}catch{}
 }
 translateChrome();
 if(window.playarrI18n){
  window.playarrI18n.translateFooter();
  window.playarrI18n.mountSwitcher();
 }
}
function translateChrome(){
 const map={games:'nav.games',tags:'nav.tags',videos:'nav.videos',feeds:'nav.feeds',consoles:'nav.consoles',saves:'nav.saves',activate:'nav.activate',storage:'nav.storage',folders:'nav.folders',scanning:'nav.scanning',metadata:'nav.metadata',general:'nav.general',status:'nav.status',tasks:'nav.tasks',audit:'nav.audit',clients:'nav.clients',analytics:'nav.analytics',downloads:'nav.downloads',logs:'nav.logs',users:'nav.users'};
 for(const [nav,key] of Object.entries(map)){
  const a=document.querySelector(`.sidebar-nav a[data-nav="${nav}"]`);
  if(!a)continue;
  const sp=a.querySelector('span');
  if(sp)sp.textContent=t(key,sp.textContent);
  else a.textContent=t(key,a.textContent);
 }
 const gs=document.querySelector('#global-search');
 if(gs)gs.placeholder=t('search.placeholder',gs.placeholder);
}
function slugify(s){
 return String(s||'').toLowerCase().normalize('NFKD').replace(/[\u0300-\u036f]/g,'').replace(/[^a-z0-9]+/g,'-').replace(/^-+|-+$/g,'');
}
let serverTaxOverrides=null,serverManualTags=null;
async function loadTaxonomy(){
 try{const r=await fetch('/api/v1/taxonomy');if(r.ok){const d=await r.json();serverTaxOverrides=d.overrides||{};serverManualTags=d.manual||[];localStorage.setItem('ps4_taxonomy_overrides',JSON.stringify(serverTaxOverrides));localStorage.setItem('ps4_manual_tags',JSON.stringify(serverManualTags));}}catch{}
}
async function syncTaxonomyToServer(){
 try{await api('taxonomy','PUT',{overrides:getTaxOverrides(),manual:getManualTags()})}catch{}
}
function getTaxOverrides(){if(serverTaxOverrides)return serverTaxOverrides;try{return JSON.parse(localStorage.getItem('ps4_taxonomy_overrides')||'{}')}catch{return {}}}
function saveTaxOverrides(m){serverTaxOverrides=m;localStorage.setItem('ps4_taxonomy_overrides',JSON.stringify(m));syncTaxonomyToServer()}
function getManualTags(){if(serverManualTags)return serverManualTags;try{return JSON.parse(localStorage.getItem('ps4_manual_tags')||'[]')}catch{return []}}
function saveManualTags(a){serverManualTags=a;localStorage.setItem('ps4_manual_tags',JSON.stringify(a));syncTaxonomyToServer()}
function tagLabel(slug,raw){
 const ov=getTaxOverrides();
 if(ov[slug])return ov[slug];
 if(uiDict['taxonomy.'+slug])return uiDict['taxonomy.'+slug];
 return raw||slug.replace(/-/g,' ').replace(/\b\w/g,ch=>ch.toUpperCase());
}
function gameGenres(g){
 const m=g.igdb||{},set=new Map();
 for(const v of [...(m.genres||[]),...(m.themes||[])]){const s=slugify(v);if(s&&!set.has(s))set.set(s,v)}
 return [...set.entries()];
}
function gameReleaseYear(g){
 const src=g.igdb?.release_date||g.release||'';
 const m=String(src).match(/(19|20)\d{2}/);
 return m?m[0]:'';
}
function gameLanguages(g){
 const m=g.igdb||{};
 const raw=m.languages||g.languages||m.audio_languages||[];
 if(Array.isArray(raw)&&raw.length)return raw.join(', ');
 if(typeof raw==='string'&&raw.trim())return raw.trim();
 return '';
}
function gameLocation(g){
 if(g.relative&&g.mapping)return `/${g.mapping}/${g.relative}`;
 try{const u=new URL(g.package_url);if(u.pathname.startsWith('/pkg/'))return decodeURIComponent(u.pathname.slice(4));}catch{}
 return g.package_url||'';
}
function buildTaxonomy(all){
 const db=new Map();
 const add=(group,raw)=>{
  const slug=slugify(raw);if(!slug)return;
  const key=group+':'+slug;
  const cur=db.get(key)||{group,slug,raw:String(raw),count:0};
  cur.count++;db.set(key,cur);
 };
 for(const g of all){
  if(g.package_type!=='game')continue;
  const m=g.igdb||{};
  for(const [,raw] of gameGenres(g))add('genres',raw);
  for(const raw of (m.developers||[]))add('developers',raw);
  for(const raw of (m.publishers||[]))add('publishers',raw);
  for(const raw of (m.game_modes||[]))add('game_modes',raw);
 }
 for(const mt of getManualTags()){
  const key=mt.group+':'+mt.slug;
  if(!db.has(key))db.set(key,{group:mt.group,slug:mt.slug,raw:mt.label||mt.slug,count:0,manual:true});
 }
 return [...db.values()].sort((a,b)=>a.group.localeCompare(b.group)||b.count-a.count||a.slug.localeCompare(b.slug));
}
const el=(tag,text,cls)=>{const n=document.createElement(tag);if(text!==undefined)n.textContent=String(text);if(cls)n.className=cls;return n};
const TOAST_POSITIONS=['top-right','top-left','bottom-right','bottom-left'];
function getToastPosition(){
 const p=localStorage.getItem('ps4_toast_position')||'top-right';
 return TOAST_POSITIONS.includes(p)?p:'top-right';
}
function getToastDuration(){
 const n=Number(localStorage.getItem('ps4_toast_duration'));
 if(!Number.isFinite(n))return 6;
 return Math.min(20,Math.max(1,Math.round(n)));
}
function ensureToastContainer(){
 let c=document.querySelector('#toast-container');
 if(!c){
  c=el('div',undefined,'toast-container');
  c.id='toast-container';
  document.body.append(c);
 }
 c.className='toast-container pos-'+getToastPosition();
 return c;
}
async function copyRawText(value){
 if(window.isSecureContext&&navigator.clipboard?.writeText){
  try{await navigator.clipboard.writeText(value);return true}catch{}
 }
 const active=document.activeElement,buffer=el('textarea');
 buffer.value=value;buffer.readOnly=true;buffer.className='clipboard-buffer';
 buffer.setAttribute('aria-label','Clipboard buffer');
 (document.querySelector('dialog[open]')||document.body).append(buffer);
 let copied=false;
 try{buffer.focus({preventScroll:true});buffer.select();buffer.setSelectionRange(0,value.length);copied=document.execCommand('copy')}catch{}
 finally{buffer.remove();if(active?.isConnected)active.focus({preventScroll:true})}
 return copied;
}
function notify(text,error=false){
 const msg=String(text??'').trim();
 if(!msg)return;
 const container=ensureToastContainer();
 const durationMs=getToastDuration()*1000;
 const toast=el('div',undefined,'toast '+(error?'error':'success'));
 toast.setAttribute('role',error?'alert':'status');
 toast.setAttribute('aria-live',error?'assertive':'polite');
 toast.title=t('toast.click_to_copy','Click to copy · Hover to pause');
 const body=el('div',undefined,'toast-body');
 const icon=el('span',error?'!':'✓','toast-icon');
 const contentWrap=el('div',undefined,'toast-content');
 const txt=el('div',msg,'toast-text');
 const meta=el('div',undefined,'toast-meta');
 const hint=el('span',t('toast.click_to_copy','Click to copy · Hover to pause'),'toast-hint');
 meta.append(hint);
 contentWrap.append(txt,meta);
 const closeBtn=el('button','×','toast-close');
 closeBtn.type='button';
 closeBtn.setAttribute('aria-label','Close notification');
 body.append(icon,contentWrap,closeBtn);
 const track=el('div',undefined,'toast-progress-track');
 const bar=el('div',undefined,'toast-progress-bar');
 track.append(bar);
 toast.append(body,track);
 container.append(toast);
 let remaining=durationMs,lastTs=performance.now(),paused=false,closed=false,rafId=0,copiedTimer=0;
 const dismiss=()=>{
  if(closed)return;
  closed=true;
  cancelAnimationFrame(rafId);
  clearTimeout(copiedTimer);
  toast.classList.add('closing');
  setTimeout(()=>toast.remove(),180);
 };
 const step=now=>{
  if(closed)return;
  if(!paused){
   const dt=now-lastTs;
   remaining=Math.max(0,remaining-dt);
   bar.style.transform=`scaleX(${remaining/durationMs})`;
   if(remaining<=0){dismiss();return}
  }
  lastTs=now;
  rafId=requestAnimationFrame(step);
 };
 toast.addEventListener('mouseenter',()=>{
  paused=true;
  toast.classList.add('paused');
  if(!hint.classList.contains('toast-copied'))hint.textContent=t('toast.paused','Paused · Click to copy');
 });
 toast.addEventListener('mouseleave',()=>{
  paused=false;
  lastTs=performance.now();
  toast.classList.remove('paused');
  if(!hint.classList.contains('toast-copied'))hint.textContent=t('toast.click_to_copy','Click to copy · Hover to pause');
 });
 closeBtn.addEventListener('click',ev=>{ev.stopPropagation();dismiss()});
 toast.addEventListener('click',async()=>{
  const ok=await copyRawText(msg);
  if(ok){
   clearTimeout(copiedTimer);
   hint.textContent=t('toast.copied','Copied to clipboard!');
   hint.className='toast-copied';
   copiedTimer=setTimeout(()=>{
    if(closed)return;
    hint.className='toast-hint';
    hint.textContent=paused?t('toast.paused','Paused · Click to copy'):t('toast.click_to_copy','Click to copy · Hover to pause');
   },1500);
  }
 });
 rafId=requestAnimationFrame(step);
}
let pendingRequests=0,requestTimer;
const requestStatus=document.querySelector('#request-status');
function requestStarted(){
 pendingRequests++;document.querySelector('main').setAttribute('aria-busy','true');
 if(pendingRequests===1)requestTimer=setTimeout(()=>{requestStatus.hidden=false},150);
}
function requestFinished(){
 pendingRequests=Math.max(0,pendingRequests-1);
 if(!pendingRequests){clearTimeout(requestTimer);requestStatus.hidden=true;document.querySelector('main').setAttribute('aria-busy','false')}
}
async function api(path,method='GET',body,quiet=false){
 if(!quiet)requestStarted();
 try{
  const options={method,headers:{'X-CSRF-Token':csrf}};
  if(body!==undefined){options.headers['Content-Type']='application/json';options.body=JSON.stringify(body)}
  let r;try{r=await fetch('/api/v1/'+path,options)}catch{throw Error('Cannot reach the server. Check your connection and that the server is running, then try again.')}
  let b;try{b=await r.json()}catch{throw Error(`The server returned an unexpected response (${r.status}). Check the server logs or reverse proxy, then try again.`)}
  if(!r.ok){
   if(r.status===401&&location.pathname!=='/login'&&location.pathname!=='/setup'){
    location.href='/login?expired=1&next='+encodeURIComponent(location.pathname);
    throw Error('Session expired. Redirecting to login...');
   }
   const defaults={401:'Please sign in again. Your session may have expired.',403:'This action could not be verified. Reload the page and try again.',409:'A scan is already running. Wait for it to finish or cancel it first.',429:'Too many sign-in attempts. Wait 15 minutes, then try again.'};
   throw Error((['login required','CSRF token required'].includes(b.error)?defaults[r.status]:b.error)||defaults[r.status]||`Request failed (${r.status}). Please try again.`);
  }
  return b;
 }finally{if(!quiet)requestFinished()}
}

function button(text,fn,cls){
 const b=el('button',text,cls);b.type='button';
 b.addEventListener('click',async()=>{b.disabled=true;try{await fn()}catch(e){notify(e.message,true)}finally{b.disabled=false}});return b;
}
function field(parent,text,value,type='text',help=''){
 const l=el('label',text),i=el('input');i.type=type;
 if(type==='checkbox')i.checked=Boolean(value);else i.value=value??'';
 l.append(i);if(help)l.append(el('small',help,'hint'));parent.append(l);return i;
}
function invalid(input,text){
 for(const old of input.parentElement.querySelectorAll('.field-error'))old.remove();input.setAttribute('aria-invalid','true');const hint=el('span',text,'field-error');input.parentElement.append(hint);input.focus();
 input.addEventListener('input',()=>{input.removeAttribute('aria-invalid');hint.remove();message.textContent=''},{once:true});throw Error(text);
}
function scanProgress(){
 const box=el('div',undefined,'scan-progress'),top=el('div',undefined,'scan-top'),title=el('span',undefined,'scan-title'),count=el('span',undefined,'scan-count'),bar=el('progress'),note=el('p',undefined,'scan-current'),current=el('p',undefined,'scan-current');
 bar.setAttribute('aria-label','Scan progress');top.append(title,count);box.append(top,bar,note,current);
 return {box,update(j,packages){
  const phase=j.phase|| (j.running?'discovering':'idle');
  const titles={idle:'Ready to scan',discovering:'Finding package files',reading:'Checking package files',publishing:'Saving the library',metadata:'Checking game details',complete:'Scan complete',cancelled:'Scan stopped',failed:'Scan could not finish'};
  title.textContent=titles[phase]||'Scanning';
  let done=0,total=0;
  if(phase==='metadata'){done=j.metadata_done||0;total=j.metadata_total||0;count.textContent=total?`${done} of ${total} titles`:''}
  else if(phase==='reading'){done=j.visited||0;total=j.total||0;count.textContent=`${done}${total?' of '+total:''} packages checked`}
  else count.textContent=`${packages||0} packages in library`;
  if(!j.running){bar.max=1;bar.value=phase==='failed'?0:1}
  else if(total){bar.max=total;bar.value=Math.min(done,total)}else bar.removeAttribute('value');
  note.textContent=phase==='metadata'?'Packages are available now. Saved details and screenshots are reused; only missing, changed or expired data needs work.':phase==='discovering'?'Looking through your enabled folders, including subfolders.':phase==='reading'?'Unchanged packages use saved headers and covers. Only new or changed packages are read.':phase==='cancelled'?'Packages already published remain available. You can start another scan when ready.':phase==='idle'?'Add a folder, then choose Scan now.':phase==='complete'?(j.errors?.length||j.warnings?'Finished with warnings. See Administration for details.':'Your library is up to date.'):phase==='failed'?'Check the errors below or in Administration. Existing published packages remain available.':'Updating catalogs and the local cache.';
  current.textContent=j.current||'';
 }};
}
function area(parent,label,value){const l=el('label',label),i=el('textarea');i.value=value;l.append(i);parent.append(l);return i}
async function copy(value,source){
 // The modern API is restricted to secure contexts; LAN HTTP needs the
 // synchronous copy-command fallback inside the user's button activation.
 if(window.isSecureContext&&navigator.clipboard?.writeText){
  try{await navigator.clipboard.writeText(value);notify('Link copied');return}catch{}
 }
 const active=document.activeElement,buffer=el('textarea');buffer.value=value;buffer.readOnly=true;buffer.className='clipboard-buffer';buffer.setAttribute('aria-label','Clipboard buffer');
 (document.querySelector('dialog[open]')||document.body).append(buffer);
 let copied=false;
 try{buffer.focus({preventScroll:true});buffer.select();buffer.setSelectionRange(0,value.length);copied=document.execCommand('copy')}catch{}
 finally{buffer.remove();if(active?.isConnected)active.focus({preventScroll:true})}
 if(copied){notify('Link copied');return}
 // When browser policy blocks both methods, select the existing URL instead
 // of opening another modal or claiming that copying succeeded.
 const target=source||el('input');target.value=value;target.readOnly=true;
 if(!source){target.setAttribute('aria-label','Link to copy');(document.querySelector('#details[open] #detail-content')||content).append(target)}
 target.focus();target.select();target.setSelectionRange(0,value.length);
 notify('Your browser blocked automatic copying. The link is selected; press Ctrl+C or ⌘C to copy it.');
}

function feedList(cats){
 const d=el('div',undefined,'feeds');d.append(el('h2','Game feeds'),el('p','Copy the feed URL you want to use in PS4 Games Installer.','muted'));
 for(const cat of Object.keys(cats).sort()){
  const row=el('div',undefined,'feed'),i=el('input');i.readOnly=true;i.value=feedURLs[cat]||location.origin+'/feeds/'+encodeURIComponent(cat);i.setAttribute('aria-label',cat+' feed URL');row.append(el('span',cat),i,button('Copy',()=>copy(i.value,i)));d.append(row);
 }
 return d;
}
function safeURL(s){try{const u=new URL(s,location.origin);if(['http:','https:'].includes(u.protocol))return u.href}catch{}return ''}
function youtubeID(video){
 const valid=id=>typeof id==='string'&&/^[A-Za-z0-9_-]{11}$/.test(id);
 if(valid(video?.video_id))return video.video_id;
 try{const u=new URL(video?.url);if(u.protocol!=='https:'&&u.protocol!=='http:')return '';if(u.username||u.password||u.port)return '';let id='';
  if(u.hostname==='youtu.be')id=u.pathname.slice(1);
  else if(['youtube.com','www.youtube.com','m.youtube.com','www.youtube-nocookie.com'].includes(u.hostname)){
   if(u.pathname==='/watch')id=u.searchParams.get('v');
   else if(/^\/(embed|shorts|live)\//.test(u.pathname))id=u.pathname.split('/')[2];
  }return valid(id)?id:'';
 }catch{return ''}
}
function appendVideos(panel,videos){
 if(!Array.isArray(videos))return;
 const section=el('section',undefined,'videos'),seen=new Set();
 for(const video of videos){const id=youtubeID(video);if(!id||seen.has(id))continue;seen.add(id);
  const item=el('figure',undefined,'video'),frame=el('iframe'),name=typeof video?.name==='string'&&video.name.trim()?video.name:'Game video';
  frame.src='https://www.youtube-nocookie.com/embed/'+id+'?playsinline=1';frame.title=name;frame.loading='lazy';frame.width='640';frame.height='360';frame.referrerPolicy='strict-origin-when-cross-origin';frame.allow='encrypted-media; fullscreen; picture-in-picture';frame.allowFullscreen=true;
  const watch=el('a','Watch on YouTube');watch.href='https://www.youtube.com/watch?v='+id;watch.target='_blank';watch.rel='noopener noreferrer';
  item.append(el('figcaption',name),frame,watch);section.append(item);
 }
 if(seen.size){section.prepend(el('h3','Videos'));panel.append(section)}
}
function openChangelogModal(title,entries){
 const d=el('dialog',undefined,'hero-dialog inspect-dialog');
 const head=el('div',undefined,'inspect-head');
 head.append(el('h3',`${title} — ${t('details.changelog','Changelog')}`),button('✕',()=>d.close(),'icon-btn'));
 d.append(head);
 const body=el('div',undefined,'inspect-body');
 for(const ch of entries){
  const card=el('div',undefined,'changelog-entry');
  const h=el('div',undefined,'changelog-head');
  h.append(el('span',`v${ch.version}`,'pkg-tag fw src-pkg'));
  if(ch.lang&&ch.lang!=='default')h.append(el('span',ch.lang,'pkg-tag lang src-pkg'));
  card.append(h,el('pre',ch.text,'changelog-text src-pkg'));
  body.append(card);
 }
 d.append(body);
 d.onclick=e=>{if(e.target===d)d.close()};
 d.onclose=()=>d.remove();
 document.body.append(d);d.showModal();
}

async function openInspectPkgModal(game,onSaved){
 const d=el('dialog',undefined,'hero-dialog inspect-dialog');
 const head=el('div',undefined,'inspect-head');
 head.append(el('h3',`🔍 ${t('details.inspect_pkg','Inspect PKG')} — ${game.name}`),button('✕',()=>d.close(),'icon-btn'));
 d.append(head);
 const body=el('div',undefined,'inspect-body');
 body.append(el('p',t('inspect.loading','Reading PKG header, param.sfo & changeinfo.xml…'),'muted'));
 d.append(body);
 d.onclick=e=>{if(e.target===d)d.close()};
 d.onclose=()=>d.remove();
 document.body.append(d);d.showModal();
 let res;
 try{
  res=await api('pkg/inspect','POST',{package_url:game.package_url});
 }catch(e){
  body.innerHTML='';body.append(el('p',e.message||'Failed to inspect PKG','error'));return;
 }
 body.innerHTML='';
 const pkg=res.pkg||{},pm=pkg.meta||{},curMeta=game.igdb||{},ov=res.override||{},fs=ov.field_sources||curMeta.field_sources||{};
 const summaryBar=el('div',undefined,'inspect-summary');
 summaryBar.append(el('div',`📁 ${res.file_path||''}`,'pkg-path src-pkg'));
 const badges=el('div',undefined,'pkg-tags');
 if(pm.entry_names&&pm.entry_names.length)badges.append(el('span',`${pm.entry_names.length} CNT entries`,'pkg-tag src-pkg'));
 if(pm.has_pic0)badges.append(el('span','pic0.png','pkg-tag fix src-pkg'));
 if(pm.has_pic1)badges.append(el('span','pic1.png','pkg-tag fix src-pkg'));
 if(pm.changelog&&pm.changelog.length)badges.append(el('span',`${pm.changelog.length} ${t('details.changelog','Changelog')}`,'pkg-tag fw src-pkg'));
 if(pkg.encrypted_entries)badges.append(el('span',`${pkg.encrypted_entries} encrypted`,'pkg-tag warn'));
 summaryBar.append(badges);
 body.append(summaryBar);

 const fmtVal=v=>{
  if(v===undefined||v===null||v==='')return '—';
  if(Array.isArray(v))return v.length?v.join(', '):'—';
  return String(v);
 };
 const rows=[
  {key:'title',label:t('inspect.field_title','Title'),pkgVal:pkg.title||'',metaVal:curMeta.title||curMeta.name||game.name||'',def:'metadata'},
  {key:'version',label:t('details.col_version','Version'),pkgVal:pkg.version||'',metaVal:curMeta.version||game.version||'',def:'pkg'},
  {key:'min_fw',label:'Min FW',pkgVal:pkg.firmware||'',metaVal:curMeta.min_fw||game.min_fw||'',def:'pkg'},
  {key:'region',label:t('details.region','Region'),pkgVal:res.region||'',metaVal:curMeta.region||game.region||'',def:'pkg'},
  {key:'languages',label:t('details.languages','Languages'),pkgVal:pm.languages||[],metaVal:curMeta.languages||game.languages||[],def:(pm.languages&&pm.languages.length&&!(curMeta.languages&&curMeta.languages.length))?'pkg':'metadata'},
  {key:'build_date',label:t('inspect.build_date','Build / Release Date'),pkgVal:pm.build_date||'',metaVal:curMeta.build_date||curMeta.release_date||game.release||'',def:'pkg'},
  {key:'sdk_version',label:'SDK Version',pkgVal:pm.sdk_version||'',metaVal:curMeta.sdk_version||'',def:'pkg'},
  {key:'parental_level',label:t('inspect.parental','Parental Level'),pkgVal:pm.parental_level||'',metaVal:curMeta.parental_level||'',def:'pkg'}
 ];
 const choices={};
 const tbl=el('table',undefined,'sonarr-table inspect-table');
 tbl.innerHTML=`<thead><tr><th>${t('inspect.col_field','Field')}</th><th>${t('inspect.col_pkg','PKG Value')}</th><th>${t('inspect.col_meta','Current Metadata')}</th><th>${t('inspect.col_use','Use')}</th></tr></thead>`;
 const tb=el('tbody');
 for(const row of rows){
  const hasPkg=row.pkgVal!==''&&row.pkgVal!==undefined&&!(Array.isArray(row.pkgVal)&&!row.pkgVal.length);
  const hasMeta=row.metaVal!==''&&row.metaVal!==undefined&&!(Array.isArray(row.metaVal)&&!row.metaVal.length);
  const initial=fs[row.key]||(hasPkg?(hasMeta?row.def:'pkg'):'metadata');
  choices[row.key]=initial;
  const tr=el('tr');
  const tdPkg=el('td',fmtVal(row.pkgVal),hasPkg?'src-pkg':'muted');
  const tdMeta=el('td',fmtVal(row.metaVal),hasMeta?'':'muted');
  const tdPick=el('td');
  const pickWrap=el('div',undefined,'inspect-radios');
  const mkRadio=(src,lbl,enabled)=>{
   const lab=el('label',undefined,enabled?'':'muted');
   const inp=document.createElement('input');inp.type='radio';inp.name='insp-'+row.key;inp.value=src;
   inp.disabled=!enabled;inp.checked=choices[row.key]===src;
   inp.onchange=()=>{if(inp.checked)choices[row.key]=src};
   lab.append(inp,' '+lbl);return lab;
  };
  pickWrap.append(mkRadio('pkg','PKG',hasPkg),mkRadio('metadata','Meta',hasMeta));
  tdPick.append(pickWrap);
  tr.append(el('td',row.label),tdPkg,tdMeta,tdPick);
  tb.append(tr);
 }
 tbl.append(tb);body.append(tbl);

 if(pm.changelog&&pm.changelog.length){
  const clSec=el('details',undefined,'inspect-changelog');
  clSec.append(el('summary',`${t('details.changelog','Changelog')} (changeinfo.xml — ${pm.changelog.length})`));
  for(const ch of pm.changelog){
   const card=el('div',undefined,'changelog-entry');
   const h=el('div',undefined,'changelog-head');
   h.append(el('span',`v${ch.version}`,'pkg-tag fw src-pkg'));
   if(ch.lang&&ch.lang!=='default')h.append(el('span',ch.lang,'pkg-tag lang src-pkg'));
   card.append(h,el('pre',ch.text,'changelog-text src-pkg'));
   clSec.append(card);
  }
  body.append(clSec);
 }

 const foot=el('div',undefined,'inspect-foot');
 foot.append(el('span',t('inspect.bold_hint','Fields sourced from PKG are displayed in subtle bold across the app.'),'muted'));
 const actions=el('div',undefined,'row-actions');
 actions.append(button(t('inspect.cancel','Cancel'),()=>d.close()));
 actions.append(button('💾 '+t('inspect.save','Save Metadata'),async()=>{
  const values={},field_sources={};
  for(const row of rows){
   const src=choices[row.key];
   field_sources[row.key]=src;
   if(src==='pkg'){
    if(row.pkgVal!==''&&row.pkgVal!==undefined&&!(Array.isArray(row.pkgVal)&&!row.pkgVal.length)){
     values[row.key]=row.pkgVal;
     if(row.key==='title')values.name=row.pkgVal;
    }
   }else{
    if(row.metaVal!==''&&row.metaVal!==undefined&&!(Array.isArray(row.metaVal)&&!row.metaVal.length)){
     values[row.key]=row.metaVal;
    }
   }
  }
  if(pm.changelog&&pm.changelog.length)values.changelog=pm.changelog;
  try{
   await api('metadata/choice','POST',{title_id:game.title_id||pkg.title_id,values,field_sources});
   game.igdb=Object.assign({},game.igdb||{},values,{field_sources});
   if(values.name)game.name=values.name;
   if(values.version)game.version=values.version;
   if(values.min_fw)game.min_fw=values.min_fw;
   if(values.region)game.region=values.region;
   game.pkg_meta=pm;
   notify(t('inspect.saved','Metadata saved. PKG-sourced fields are highlighted in bold.'));
   d.close();
   if(onSaved)onSaved();
  }catch(e){notify(e.message||'Save failed',true)}
 },'primary'));
 foot.append(actions);
 body.append(foot);
}

function showDetails(game,allPackages=[],targetContainer=null,onBack=null,onFilterTag=null){
 const panel=targetContainer||document.querySelector('#detail-content');
 const isInline=Boolean(targetContainer);
 if(isInline)document.body.classList.add('details-open');
 const metadata=game.igdb||{};
 const wrap=el('div',undefined,'details-page');

 // Action Bar (Sonarr-style: Back, Refresh & Scan, Inspect PKG, Manage Updates, Manage DLC, Delete)
 if(isInline){
  const bar=el('div',undefined,'details-actionbar');
  if(onBack)bar.append(button(t('details.back','← Back to Games'),()=>{document.body.classList.remove('details-open');onBack()},'back-btn'));
  bar.append(button('⟳ '+t('details.refresh_scan','Refresh & Scan'),async()=>{
   await api('scan','POST',{force:false});
   notify('Scan started to refresh game metadata.');
  }));
  bar.append(button('🔍 '+t('details.inspect_pkg','Inspect PKG'),()=>{
   openInspectPkgModal(game,()=>{
    panel.innerHTML='';
    showDetails(game,allPackages,targetContainer,onBack,onFilterTag);
   });
  }));
  bar.append(button('↓ '+t('details.manage_updates','Manage Updates'),()=>{
   const elu=document.querySelector('#updates-section');if(elu)elu.scrollIntoView({behavior:'smooth'});
  }));
  bar.append(button('+ '+t('details.manage_dlc','Manage DLC'),()=>{
   const eld=document.querySelector('#dlc-section');if(eld)eld.scrollIntoView({behavior:'smooth'});
  }));
  bar.append(button('🗑 '+t('details.delete','Delete'),async()=>{
   if(!confirm(t('details.delete_confirm','Remove this game and its metadata from the server? (Physical PKG files on disk are not deleted.)')))return;
   await api('exclusions','PUT',{package_url:game.package_url,is_excluded:true});
   game.is_excluded=true;
   notify(t('details.deleted','Game removed from server library.'));
   document.body.classList.remove('details-open');
   if(onBack)onBack();
  },'danger'));
  wrap.append(bar);
 }

 // Full-width Hero Banner with Backdrop
 const backdrop=safeURL(metadata.media?.backdrop||metadata.media?.screenshots?.[0]?.url||game.cover_url||'');
 const hero=el('div',undefined,'sonarr-hero');
 if(backdrop)hero.style.backgroundImage=`url("${backdrop.replace(/"/g,'')}")`;
 const overlay=el('div',undefined,'sonarr-hero-overlay');
 const poster=el('img',undefined,'sonarr-hero-poster');
 poster.src=safeURL(game.cover_url)||'/fallback.svg';poster.alt=game.name;poster.onerror=()=>{poster.onerror=null;poster.src='/fallback.svg'};
 const meta=el('div',undefined,'sonarr-hero-meta');
 const fieldSources=metadata.field_sources||{};
 const isPkgField=(key,defaultPkg=false)=>{
  if(fieldSources[key]==='pkg')return true;
  if(fieldSources[key]==='metadata')return false;
  return defaultPkg;
 };
 const titleNode=el('h1',game.name);
 if(isPkgField('title',!metadata.summary&&!metadata.url))titleNode.classList.add('src-pkg');
 meta.append(titleNode);

 const subline=el('div',undefined,'sonarr-subline');
 const yr=gameReleaseYear(game);
 if(Number(metadata.user_rating)>0){const rt=el('span',`♥ ${Math.round(metadata.user_rating)}%`,'sonarr-heart');subline.append(rt);}
 if(yr){const ys=el('span',yr);if(isPkgField('release_date',false))ys.classList.add('src-pkg');subline.append(ys);}
 subline.append(el('span',game.title_id||'Homebrew','src-pkg'));
 if(game.content_id)subline.append(el('span',game.content_id,'muted src-pkg'));
 meta.append(subline);

 // Links row: Source + How to Play + Walkthrough + Cheats
 const qTitle=encodeURIComponent(game.name+' PS4');
 const linksRow=el('div',undefined,'sonarr-links-row');
 const mkLink=(label,href)=>{const a=el('a',label,'link-chip');a.href=href;a.target='_blank';a.rel='noopener noreferrer';return a};
 linksRow.append(mkLink('↗ '+t('details.how_to_play','How to Play'),`https://www.google.com/search?q=${qTitle}+how+to+play+guide`));
 linksRow.append(mkLink('↗ '+t('details.walkthrough','Walkthrough'),`https://www.google.com/search?q=${qTitle}+walkthrough`));
 linksRow.append(mkLink('↗ '+t('details.cheats','Cheats'),`https://www.google.com/search?q=${qTitle}+cheats+codes`));
 if(metadata.url){const u=safeURL(metadata.url);if(u)linksRow.append(mkLink('↗ IGDB',u));}
 linksRow.append(button(t('details.copy_url','Copy Package URL'),()=>copy(game.package_url),'primary'));
 meta.append(linksRow);

 // Info Chips (Size, Version, Min FW, Region, Languages, Updates/DLC)
 const related=(game.title_id&&allPackages.length)?allPackages.filter(p=>p.title_id===game.title_id&&p.package_url!==game.package_url):[];
 const updItems=related.filter(p=>p.package_type==='update');
 const dlcItems=related.filter(p=>p.package_type==='dlc');
 const chips=el('div',undefined,'tag-pills');
 const addChip=(txt,cls='info-chip',fromPkg=false)=>{
  if(!txt)return;
  const s=el('span',txt,fromPkg?`${cls} src-pkg`:cls);
  if(fromPkg)s.title=t('inspect.source_pkg','Source: PKG');
  chips.append(s);
 };
 const pkgMeta=game.pkg_meta||{};
 addChip((game.package_type||'game').toUpperCase(),'info-chip green',true);
 if(game.size)addChip(formatSize(game.size),'info-chip blue',true);
 if(game.version)addChip(`v${game.version}`,'info-chip',isPkgField('version',true));
 if(game.min_fw)addChip(`Min FW ${game.min_fw}`,'info-chip',isPkgField('min_fw',true));
 if(game.region)addChip(`${t('details.region','Region')}: ${game.region}`,'info-chip',isPkgField('region',true));
 const pkgLangs=pkgMeta.languages&&pkgMeta.languages.length?pkgMeta.languages.join(', '):'';
 const metaLangs=gameLanguages(game);
 const langs=(isPkgField('languages',!metaLangs&&!!pkgLangs)&&pkgLangs)?pkgLangs:(metaLangs||pkgLangs);
 if(langs)addChip(`${t('details.languages','Languages')}: ${langs}`,'info-chip',isPkgField('languages',!metaLangs&&!!pkgLangs));
 const buildDate=metadata.build_date||pkgMeta.build_date;
 if(buildDate)addChip(`${t('inspect.build_date','Build')}: ${buildDate}`,'info-chip',isPkgField('build_date',true));
 const sdkVer=metadata.sdk_version||pkgMeta.sdk_version;
 if(sdkVer)addChip(`SDK ${sdkVer}`,'info-chip',isPkgField('sdk_version',true));
 if(metadata.has_rus_variant||(game.file_info?.tags||[]).includes('RUS variant')){
  const ruChip=el('span','RU variant','info-chip');
  ruChip.title='An ignored [RUS] package for this game is also present on disk/cloud (kept for seeding).';
  chips.append(ruChip);
 }
 const pLevel=metadata.parental_level||pkgMeta.parental_level;
 if(pLevel)addChip(`${t('inspect.parental','Parental')}: ${pLevel}`,'info-chip',isPkgField('parental_level',true));
 if(updItems.length)addChip(`${updItems.length} ${t('details.updates','Updates')}`,'info-chip blue');
 if(dlcItems.length)addChip(`${dlcItems.length} ${t('details.dlc','DLC')}`,'info-chip');
 meta.append(chips);

 // HDD Path
 const loc=gameLocation(game);
 if(loc)meta.append(el('div',`📁 ${loc}`,'hero-path'));
 overlay.append(poster,meta);hero.append(overlay);wrap.append(hero);

 // Body
 const body=el('div',undefined,'details-body');
 if(metadata.summary||metadata.storyline){
  const ov=el('section');ov.append(el('div',t('details.overview','Overview'),'section-kicker'));
  if(metadata.summary)ov.append(el('p',metadata.summary));
  if(metadata.storyline)ov.append(el('p',metadata.storyline,'muted'));
  body.append(ov);
 }

 // Install Notes (synced immediately as a dedicated tab in the PS4 client app)
 const canEditNotes=Boolean(window._playarrIsAdmin&&game.title_id);
 const existingNotes=(game.install_notes||'').trim();
 if(canEditNotes||existingNotes){
  const nc=el('section',undefined,'install-notes-card');
  const nh=el('div',undefined,'install-notes-head');
  const nt=el('div',undefined,'section-kicker');nt.style.margin='0';nt.textContent=t('details.install_notes','Install Notes');
  const nb=el('span','PS4 Tab: Install Notes','info-chip blue');nb.style.fontSize='11px';
  nh.append(nt,nb);nc.append(nh);
  if(canEditNotes){
   const hint=el('p','Add custom installation steps, backport info, DLC order, or warnings. Appears immediately in the PS4 client under the "INSTALL NOTES" tab.','muted');
   hint.style.margin='6px 0 8px';hint.style.fontSize='12.5px';
   const ta=document.createElement('textarea');
   ta.className='install-notes-input';
   ta.rows=4;
   ta.maxLength=16000;
   ta.placeholder='Example:\n1. Install Base Game first.\n2. Install Update v1.35 + Backport 5.05/6.72/9.00.\n3. Restart PS4 if trophies fail to load.';
   ta.value=existingNotes;
   const nRow=el('div',undefined,'row');nRow.style.gap='8px';nRow.style.marginTop='8px';
   nRow.append(
    button('Save Install Notes',async()=>{
     const res=await api('games/notes','PUT',{title_id:game.title_id,install_notes:ta.value});
     game.install_notes=res.install_notes||'';
     ta.value=game.install_notes;
     notify('Install notes saved and published to PS4 client.');
    },'primary'),
    button('Clear',async()=>{
     if(!ta.value.trim()&&!game.install_notes)return;
     const res=await api('games/notes','PUT',{title_id:game.title_id,install_notes:''});
     game.install_notes='';
     ta.value='';
     notify('Install notes cleared.');
    })
   );
   nc.append(hint,ta,nRow);
  }else{
   const pre=el('div',existingNotes,'install-notes-view');
   nc.append(pre);
  }
  body.append(nc);
 }

 // Clickable Taxonomy Cards (Developers, Publishers, Genres, Game Modes)
 const taxGrid=el('section',undefined,'taxonomy-grid');
 const makeTaxCard=(title,filterKey,rawList)=>{
  if(!rawList||!rawList.length)return;
  const card=el('div',undefined,'taxonomy-card');
  card.append(el('h4',title));
  const seen=new Set();
  for(const raw of rawList){
   const slug=slugify(raw);if(!slug||seen.has(slug))continue;seen.add(slug);
   const btn=el('button',tagLabel(slug,raw),'tag-btn');btn.type='button';
   btn.onclick=()=>{
    if(isInline)document.body.classList.remove('details-open');
    if(onFilterTag)onFilterTag(filterKey,slug);
    else location.href=`/library?${filterKey}=${encodeURIComponent(slug)}`;
   };
   card.append(btn);
  }
  taxGrid.append(card);
 };
 makeTaxCard(t('details.genres','Genres'),'genre',gameGenres(game).map(([,r])=>r));
 makeTaxCard(t('details.developers','Developers'),'developer',metadata.developers);
 makeTaxCard(t('details.publishers','Publishers'),'publisher',metadata.publishers);
 makeTaxCard(t('details.game_modes','Game Modes'),'mode',metadata.game_modes);
 if(taxGrid.children.length)body.append(taxGrid);

 // Updates & DLC sections
 const makePkgSection=(id,title,items,emptyText)=>{
  const sec=el('section',undefined,'accordion-card');sec.id=id;
  const head=el('div',undefined,'accordion-head'),left=el('div',undefined,'accordion-head-left');
  left.append(el('span',title),el('span',`${items.length}`,'badge'));
  const totalBytes=items.reduce((s,i)=>s+(Number(i.size)||0),0);
  head.append(left,el('span',totalBytes?formatSize(totalBytes):'—','muted'));
  sec.append(head);
  if(!items.length){
   const p=el('p',emptyText,'muted');p.style.padding='14px 18px';p.style.margin='0';sec.append(p);
  }else{
   const tbl=el('table',undefined,'sonarr-table pkg-table');
   tbl.innerHTML=`<thead><tr><th>${t('details.col_package','Name / File / Path')}</th><th>${t('details.col_version','Version')}</th><th>${t('details.col_size','Size')}</th><th>${t('details.col_actions','Action')}</th></tr></thead>`;
   const tb=el('tbody');
   for(const item of items){
    const tr=el('tr');
    const fi=item.file_info||{};
    const loc=fi.relative_path?((fi.mapping?`/${fi.mapping}/`:'')+fi.relative_path):gameLocation(item);
    const fname=fi.file_name||(loc?loc.split('/').pop():'');
    const tdName=el('td',undefined,'pkg-cell');
    const titleText=fi.label&&!String(item.name||'').toLowerCase().includes(fi.label.toLowerCase())?`${item.name} — ${fi.label}`:item.name;
    tdName.append(el('div',titleText,'pkg-title'));
    if(fi.tags&&fi.tags.length){
     const tagsEl=el('div',undefined,'pkg-tags');
     for(const tag of fi.tags){
      const low=tag.toLowerCase();
      let cls='pkg-tag';
      if(low.includes('backport')||low.startsWith('fw '))cls+=' fw';
      else if(low.includes('fix'))cls+=' fix';
      else if(low==='text + voice'||low==='voice'||low==='text'||['rus','eng','fr','de','es','it','pt','pl','jpn','ukr','ro'].includes(low))cls+=' lang';
      else if(low==='fxd'||low==='repack'||low.startsWith('pre-order'))cls+=' warn';
      tagsEl.append(el('span',tag,cls));
     }
     tdName.append(tagsEl);
    }
    if(fname)tdName.append(el('div',`📄 ${fname}`,'pkg-file'));
    if(loc)tdName.append(el('div',`📁 ${loc}`,'pkg-path'));
    const verStr=item.version||(fi.parsed_version?fi.parsed_version:'—');
    const tdVer=el('td',verStr);
    if(fi.app_version&&fi.base_version&&fi.app_version!==fi.base_version){
     tdVer.append(el('div',`${fi.base_version} → ${fi.app_version}`,'pkg-path'));
    }
    tr.append(tdName,tdVer,el('td',formatSize(item.size)));
    const tdAct=el('td');
    const actWrap=el('div',undefined,'row-actions');
    actWrap.append(button('Copy URL',()=>copy(item.package_url),'icon-btn'));
    if(loc)actWrap.append(button(t('details.copy_path','Copy Path'),()=>copy(loc),'icon-btn'));
    if(item.pkg_meta&&item.pkg_meta.changelog&&item.pkg_meta.changelog.length){
     actWrap.append(button(t('details.changelog','Changelog'),()=>openChangelogModal(item.name,item.pkg_meta.changelog),'icon-btn'));
    }
    tdAct.append(actWrap);
    tr.append(tdAct);tb.append(tr);
   }
   tbl.append(tb);sec.append(tbl);
  }
  return sec;
 };
 body.append(makePkgSection('updates-section',t('details.updates','Updates'),updItems,t('details.no_updates','No updates available for this title.')));
 body.append(makePkgSection('dlc-section',t('details.dlc','DLC'),dlcItems,t('details.no_dlc','No DLC available for this title.')));

 // Media Gallery (Screenshots + Videos)
 const shotsList=metadata.media?.screenshots||[];
 const vidsList=metadata.videos||[];
 if(shotsList.length||vidsList.length){
  const gal=el('section');gal.append(el('div',t('details.gallery','Media Gallery'),'section-kicker'));
  if(shotsList.length){
   const gg=el('div',undefined,'gallery-grid');
   for(const shot of shotsList){
    const src=safeURL(shot.url);if(!src)continue;
    const btn=el('button',undefined,'gallery-item');btn.type='button';
    const img=el('img');img.src=src;img.loading='lazy';img.alt='Screenshot';
    btn.append(img);
    btn.onclick=()=>{
     const d=el('dialog');d.className='hero-dialog';d.style.padding='12px';
     const full=el('img');full.src=src;full.style.width='100%';full.style.display='block';
     d.append(button('✕ Close',()=>{d.close();d.remove()}),full);
     document.body.append(d);d.showModal();
    };
    gg.append(btn);
   }
   gal.append(gg);
  }
  if(vidsList.length){
   const parsedVids=[],seenV=new Set();
   const detectVideoType=n=>{
    const s=String(n||'').toLowerCase();
    if(s.includes('walkthrough')||s.includes('guide'))return 'Walkthrough';
    if(s.includes('gameplay'))return 'Gameplay';
    if(s.includes('teaser'))return 'Teaser';
    if(s.includes('launch'))return 'Launch Trailer';
    if(s.includes('trailer'))return 'Trailer';
    if(s.includes('review'))return 'Review';
    return 'Video';
   };
   for(const v of vidsList){
    const id=youtubeID(v);if(!id||seenV.has(id))continue;seenV.add(id);
    const name=typeof v?.name==='string'&&v.name.trim()?v.name.trim():'Game video';
    parsedVids.push({id,name,type:detectVideoType(name)});
   }
   if(parsedVids.length){
    const openVideoModal=(startIdx)=>{
     let idx=startIdx;
     const d=el('dialog',undefined,'hero-dialog video-modal');
     const head=el('div',undefined,'video-modal-head');
     const titleWrap=el('div',undefined,'video-modal-title');
     const typeBadge=el('span',undefined,'badge type-update');
     const titleTxt=el('span');
     titleWrap.append(typeBadge,titleTxt);
     const closeBtn=button('✕ Close',()=>{d.close();d.remove()});
     head.append(titleWrap,closeBtn);
     const frame=el('iframe',undefined,'video-modal-frame');
     frame.allow='autoplay; encrypted-media; fullscreen; picture-in-picture';
     frame.allowFullscreen=true;frame.referrerPolicy='strict-origin-when-cross-origin';
     const nav=el('div',undefined,'video-modal-nav');
     const prevBtn=el('button','← Previous');prevBtn.type='button';
     const counter=el('span',undefined,'muted');
     const nextBtn=el('button','Next →');nextBtn.type='button';
     function renderVid(){
      const cur=parsedVids[idx];
      const prev=parsedVids[(idx-1+parsedVids.length)%parsedVids.length];
      const next=parsedVids[(idx+1)%parsedVids.length];
      typeBadge.textContent=cur.type;
      titleTxt.textContent=cur.name;
      frame.src=`https://www.youtube-nocookie.com/embed/${cur.id}?autoplay=1&playsinline=1`;
      frame.title=cur.name;
      counter.textContent=`${idx+1} / ${parsedVids.length}`;
      prevBtn.title=`Previous [${prev.type}]: ${prev.name}`;
      nextBtn.title=`Next [${next.type}]: ${next.name}`;
      prevBtn.disabled=parsedVids.length<2;
      nextBtn.disabled=parsedVids.length<2;
     }
     prevBtn.onclick=()=>{idx=(idx-1+parsedVids.length)%parsedVids.length;renderVid()};
     nextBtn.onclick=()=>{idx=(idx+1)%parsedVids.length;renderVid()};
     d.addEventListener('keydown',ev=>{
      if(ev.key==='ArrowLeft'&&parsedVids.length>1)prevBtn.click();
      if(ev.key==='ArrowRight'&&parsedVids.length>1)nextBtn.click();
     });
     d.addEventListener('close',()=>{frame.src='';d.remove()});
     nav.append(prevBtn,counter,nextBtn);
     d.append(head,frame,nav);
     document.body.append(d);renderVid();d.showModal();
    };
    const vg=el('div',undefined,'video-grid');
    parsedVids.forEach((v,i)=>{
     const card=el('button',undefined,'video-card');card.type='button';
     const tw=el('div',undefined,'video-thumb-wrap');
     const img=el('img');img.src=`https://img.youtube.com/vi/${v.id}/hqdefault.jpg`;img.loading='lazy';img.alt=v.name;
     const pb=el('div',undefined,'video-play-btn');pb.innerHTML='<span class="video-play-circle">▶</span>';
     tw.append(img,pb);
     const bd=el('div',undefined,'video-card-body');
     const badge=el('span',v.type,'badge type-update');badge.style.alignSelf='flex-start';
     bd.append(badge,el('span',v.name,'video-card-title'));
     card.append(tw,bd);
     card.onclick=()=>openVideoModal(i);
     vg.append(card);
    });
    gal.append(el('div',t('details.videos','Videos'),'section-kicker'),vg);
   }
  }
  body.append(gal);
 }

 const technical=el('details');technical.append(el('summary','All metadata'),el('pre',JSON.stringify(game,null,2)));
 body.append(technical);
 wrap.append(body);
 panel.replaceChildren(wrap);
 if(!isInline)document.querySelector('#details').showModal();
}
document.querySelector('#close-details').onclick=()=>document.querySelector('#details').close();
document.querySelector('#details').addEventListener('close',()=>document.querySelector('#detail-content').replaceChildren());
function formatSize(bytes){
 const n=Number(bytes)||0;
 if(n<=0)return '—';
 const units=['B','KB','MB','GB','TB'];
 let i=0,v=n;
 while(v>=1024&&i<units.length-1){v/=1024;i++}
 return `${v.toFixed(i>=2?1:0)} ${units[i]}`;
}
function setActiveNav(name){
 for(const a of document.querySelectorAll('.sidebar-nav a'))a.classList.toggle('active',a.dataset.nav===name);
}
function renderTagsManager(host,all){
 host.replaceChildren();
 const panel=el('div',undefined,'panel');
 panel.append(el('h2',t('tags.title','Tags & Filters')),el('p',t('tags.subtitle','Manage canonical slugs and display names. Renaming a tag updates it across the entire interface.'),'muted'));
 const addRow=el('div',undefined,'row');addRow.style.marginBottom='16px';
 const gSel=el('select');for(const [v,l] of [['genres',t('details.genres','Genres')],['developers',t('details.developers','Developers')],['publishers',t('details.publishers','Publishers')],['game_modes',t('details.game_modes','Game Modes')]]){const o=el('option',l);o.value=v;gSel.append(o)}
 const nIn=el('input');nIn.placeholder='New tag name (e.g. Open World)';
 addRow.append(gSel,nIn,button(t('tags.add','Add Tag'),()=>{
  const raw=nIn.value.trim(),slug=slugify(raw);if(!slug)return;
  const arr=getManualTags();arr.push({group:gSel.value,slug,label:raw});saveManualTags(arr);
  const ov=getTaxOverrides();ov[slug]=raw;saveTaxOverrides(ov);
  notify(t('tags.saved','Tag display name updated.'));renderTagsManager(host,all);
 },'primary'));
 panel.append(addRow);

 const list=buildTaxonomy(all);
 for(const item of list){
  const row=el('div',undefined,'tags-manager-row');
  row.append(el('span',item.group,'badge'),el('span',item.slug,'tags-slug'));
  const inp=el('input');inp.value=tagLabel(item.slug,item.raw);
  row.append(inp,el('span',`${item.count}`,'muted'),button(t('tags.save','Save'),()=>{
   const ov=getTaxOverrides();ov[item.slug]=inp.value.trim()||item.raw;saveTaxOverrides(ov);
   notify(t('tags.saved','Tag display name updated.'));
  },'primary'));
  panel.append(row);
 }
 host.append(panel);
}
async function renderVideoCache(host){
 host.replaceChildren();
 const statsBar=el('div',undefined,'stats-pills');statsBar.style.marginBottom='14px';
 const tools=el('div',undefined,'sonarr-toolbar');
 const q=el('input');q.placeholder='Filter by game, video title, or ID…';q.style.flex='2 1 220px';
 const stSel=el('select');
 for(const [v,l] of [['','All Statuses'],['ready','HLS Ready'],['mp4_only','MP4 Only'],['missing','Missing']]){
  const o=el('option',l);o.value=v;stSel.append(o);
 }
 const refreshBtn=button('⟳ Refresh',()=>load(),'primary');
 tools.append(q,stSel,refreshBtn);
 const wrap=el('div',undefined,'table-wrap');
 const tbl=el('table',undefined,'sonarr-table');
 tbl.innerHTML='<thead><tr><th>Game</th><th>Video</th><th>ID</th><th>Format</th><th>Size</th><th>Status</th><th>Actions</th></tr></thead>';
 const tb=el('tbody');tbl.append(tb);wrap.append(tbl);
 host.append(statsBar,tools,wrap);
 let rows=[];
 function draw(){
  tb.replaceChildren();
  const term=q.value.trim().toLowerCase();
  const sf=stSel.value;
  const shown=rows.filter(r=>{
   if(sf&&r.status!==sf)return false;
   if(term&&!`${r.game||''} ${r.name||''} ${r.id||''}`.toLowerCase().includes(term))return false;
   return true;
  });
  if(!shown.length){
   const tr=el('tr'),td=el('td','No videos match this filter.','muted');td.colSpan=7;td.style.padding='18px';tr.append(td);tb.append(tr);return;
  }
  for(const r of shown){
   const tr=el('tr');
   tr.append(el('td',r.game||'—'),el('td',r.name||'Game video'),el('td',r.id,'tags-slug'),el('td',(r.format||'—').toUpperCase()),el('td',formatSize(r.size)));
   const tdSt=el('td');
   const bCls=r.status==='ready'?'type-game':r.status==='mp4_only'?'type-update':'type-dlc';
   tdSt.append(el('span',r.status==='ready'?'HLS Ready':r.status==='mp4_only'?'MP4 Only':'Missing','badge '+bCls));
   const tdAct=el('td'),acts=el('div',undefined,'table-actions');
   const playA=el('a','▶ Play','icon-btn');playA.href='/watch/'+encodeURIComponent(r.id);playA.target='_blank';playA.rel='noopener noreferrer';
   acts.append(playA);
   acts.append(button('⟳ Rebuild',async()=>{
    await api('video-cache/rebuild','POST',{id:r.id});
    notify('Rebuilding HLS for '+r.id+'…');
   },'icon-btn'));
   acts.append(button('🗑',async()=>{
    if(!confirm('Delete cached MP4 & HLS files for '+r.id+'?'))return;
    await api('video-cache?id='+encodeURIComponent(r.id),'DELETE');
    notify('Deleted cached video '+r.id);
    await load();
   },'icon-btn'));
   tdAct.append(acts);
   tr.append(tdSt,tdAct);tb.append(tr);
  }
 }
 async function load(){
  try{
   const d=await api('video-cache');
   rows=Object.values(d.videos||{}).sort((a,b)=>(a.game||'').localeCompare(b.game||'')||(a.name||'').localeCompare(b.name||''));
   const mp4Only=rows.filter(r=>r.status==='mp4_only').length;
   statsBar.replaceChildren();
   for(const [lbl,val] of [
    ['Total',d.total||0],
    ['HLS Ready',d.ready||0],
    ['MP4 Only',mp4Only],
    ['Missing',Math.max(0,(d.missing||0)-mp4Only)],
    ['Disk',`${formatSize(d.total_bytes)} / ${formatSize(d.max_bytes)}`]
   ]){
    const p=el('span',undefined,'stat-pill');
    p.append(document.createTextNode(lbl+': '),el('strong',String(val)));
    statsBar.append(p);
   }
   draw();
  }catch(e){
   notify('Sign in under Settings to manage Video Cache: '+e.message,true);
  }
 }
 q.addEventListener('input',draw);
 stSel.addEventListener('change',draw);
 await load();
}
async function library(){
 const params=new URLSearchParams(location.search);
 const initialType=params.get('type')||'';
 const initialView=params.get('view')||'';
 setActiveNav(initialView==='feeds'?'feeds':initialView==='tags'?'tags':initialView==='videos'?'videos':'games');
 heading.textContent=initialView==='feeds'?t('nav.feeds','Feeds'):initialView==='tags'?t('tags.title','Tags & Filters'):initialView==='videos'?t('nav.videos','Video Cache'):t('nav.games','Games');
 document.body.classList.remove('details-open');
 document.body.classList.add('library');let cats=await api('library');feedURLs=await api('feeds');const all=[];let signedIn=false;
 async function checkSession(){try{const response=await fetch('/api/v1/auth/session');if(!response.ok){signedIn=false;return}const session=await response.json();signedIn=!session.setup;if(signedIn){csrf=session.csrf;applyRoleChrome(session);if(session.user&&session.user.role&&session.user.role!=='admin'&&['tags','videos','feeds'].includes(initialView)){location.href='/library';return;}}}catch{signedIn=false}finally{document.querySelector('#logout').hidden=!signedIn}}
 await checkSession();
 function unpack(){all.length=0;for(const [category,cat]of Object.entries(cats))for(const [url,g]of Object.entries(cat.DATA||{}))all.push({...g,category,package_url:url})}unpack();
 const scan=scanProgress();scan.box.hidden=true;content.append(scan.box);

 if(initialView==='videos'){await renderVideoCache(content);return;}
 if(initialView==='tags'){renderTagsManager(content,all);return;}
 const feeds=feedList(cats);
 if(initialView==='feeds'){
  const info=el('div',undefined,'panel');
  info.append(el('h2','PS4 Client Feed Endpoints'),el('p','Add these JSON feed URLs in PS4 Games Installer on your console. Each category exposes its own feed.','muted'));
  content.append(info,feeds);
  return;
 }

 const tax=buildTaxonomy(all);
 const tools=el('div',undefined,'sonarr-toolbar');
 const searchWrap=el('div',undefined,'search-box');
 const search=el('input');search.placeholder=t('search.placeholder','Search games, Title IDs, Content IDs…');search.setAttribute('aria-label','Search library');
 searchWrap.append(search);

 const sort=el('select');sort.setAttribute('aria-label','Sort packages');
 for(const [val,lbl] of [['name-asc',t('sort.name_asc','Sort: Name (A–Z)')],['name-desc',t('sort.name_desc','Sort: Name (Z–A)')],['size-desc',t('sort.size_desc','Sort: Size (Largest)')],['size-asc',t('sort.size_asc','Sort: Size (Smallest)')],['year-desc',t('sort.year_desc','Sort: Release Year')],['ver-desc',t('sort.ver_desc','Sort: Version')],['id-asc',t('sort.id_asc','Sort: Title ID')]]){
  const o=el('option',lbl);o.value=val;sort.append(o);
 }
 const fillSel=(sel,group,allLabel,initialVal)=>{
  sel.replaceChildren();const def=el('option',allLabel);def.value='';sel.append(def);
  for(const item of tax.filter(x=>x.group===group)){
   const o=el('option',`${tagLabel(item.slug,item.raw)} (${item.count})`);o.value=item.slug;sel.append(o);
  }
  if(initialVal)sel.value=initialVal;
 };
 const genreSel=el('select'),devSel=el('select'),pubSel=el('select'),modeSel=el('select'),type=el('select'),statusFilter=el('select');
 fillSel(genreSel,'genres',t('filter.all_genres','All Genres'),params.get('genre')||'');
 fillSel(devSel,'developers',t('filter.all_developers','All Developers'),params.get('developer')||'');
 fillSel(pubSel,'publishers',t('filter.all_publishers','All Publishers'),params.get('publisher')||'');
 fillSel(modeSel,'game_modes',t('filter.all_modes','All Game Modes'),params.get('mode')||'');
 for(const [select,values,label]of [[type,['game','update','dlc','unknown'],t('filter.all_types','All Types')],[statusFilter,['favorites','excluded','visible'],t('filter.all_statuses','All Statuses')]]){
  select.setAttribute('aria-label',label);const o=el('option',label);o.value='';select.append(o);
  for(const v of values){const option=el('option',v);option.value=v;select.append(option)}
 }
 if(initialType)type.value=initialType;else type.value='game';
 const globalSearch=document.querySelector('#global-search');
 if(globalSearch){
  globalSearch.addEventListener('input',()=>{search.value=globalSearch.value;draw()});
  search.addEventListener('input',()=>{globalSearch.value=search.value});
 }

 let viewMode=localStorage.getItem('ps4_view_mode')||'posters';
 const viewSwitch=el('div',undefined,'view-switch');viewSwitch.setAttribute('role','group');viewSwitch.setAttribute('aria-label','View mode');
 const viewBtns={};
 for(const [mode,lbl,svg] of [
  ['posters',t('view.posters','Posters'),'<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="7" height="7"/><rect x="14" y="3" width="7" height="7"/><rect x="3" y="14" width="7" height="7"/><rect x="14" y="14" width="7" height="7"/></svg>'],
  ['table',t('view.table','Table'),'<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2"><line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/></svg>'],
  ['overview',t('view.overview','Overview'),'<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="4" width="18" height="6" rx="1"/><rect x="3" y="14" width="18" height="6" rx="1"/></svg>']
 ]){
  const b=el('button');b.type='button';b.innerHTML=`${svg}<span>${lbl}</span>`;
  b.classList.toggle('active',viewMode===mode);
  b.onclick=()=>{viewMode=mode;localStorage.setItem('ps4_view_mode',mode);for(const [m,btn] of Object.entries(viewBtns))btn.classList.toggle('active',m===mode);draw()};
  viewBtns[mode]=b;viewSwitch.append(b);
 }
 tools.append(sort,genreSel,devSel,pubSel,modeSel,type,statusFilter,viewSwitch);
 const viewHost=el('div');
 content.append(tools,viewHost);

 function openGame(g){
  tools.hidden=true;
  showDetails(g,all,viewHost,()=>{tools.hidden=false;heading.textContent=t('nav.games','Games');draw()},(k,slug)=>{
   tools.hidden=false;heading.textContent=t('nav.games','Games');
   genreSel.value=k==='genre'?slug:'';
   devSel.value=k==='developer'?slug:'';
   pubSel.value=k==='publisher'?slug:'';
   modeSel.value=k==='mode'?slug:'';
   draw();
  });
 }
 async function toggleFav(g,onDone){
  try{const result=await api('favorites','PUT',{package_url:g.package_url,is_favorite:!g.is_favorite});g.is_favorite=result.is_favorite;cats[g.category].DATA[g.package_url].is_favorite=g.is_favorite;onDone()}
  catch(error){await checkSession();if(!signedIn)draw();throw error}
 }
 async function toggleExc(g,onDone){
  try{const result=await api('exclusions','PUT',{package_url:g.package_url,is_excluded:!g.is_excluded});g.is_excluded=result.is_excluded;cats[g.category].DATA[g.package_url].is_excluded=g.is_excluded;onDone()}
  catch(error){await checkSession();if(!signedIn)draw();throw error}
 }

 function draw(){
  viewHost.replaceChildren();
  const q=search.value.toLowerCase();
  const list=all.filter(g=>{
   if(type.value&&g.package_type!==type.value)return false;
   if(statusFilter.value==='favorites'&&!g.is_favorite)return false;
   if(statusFilter.value==='excluded'&&!g.is_excluded)return false;
   if(statusFilter.value==='visible'&&g.is_excluded)return false;
   if(genreSel.value&&!gameGenres(g).some(([s])=>s===genreSel.value))return false;
   if(devSel.value&&!(g.igdb?.developers||[]).some(d=>slugify(d)===devSel.value))return false;
   if(pubSel.value&&!(g.igdb?.publishers||[]).some(p=>slugify(p)===pubSel.value))return false;
   if(modeSel.value&&!(g.igdb?.game_modes||[]).some(m=>slugify(m)===modeSel.value))return false;
   return `${g.name} ${g.title_id} ${g.content_id}`.toLowerCase().includes(q);
  });
  list.sort((a,b)=>{
   switch(sort.value){
    case 'name-desc':return (b.name||'').localeCompare(a.name||'');
    case 'size-desc':return (Number(b.size)||0)-(Number(a.size)||0);
    case 'size-asc':return (Number(a.size)||0)-(Number(b.size)||0);
    case 'year-desc':return gameReleaseYear(b).localeCompare(gameReleaseYear(a));
    case 'ver-desc':return (b.version||'').localeCompare(a.version||'');
    case 'id-asc':return (a.title_id||'').localeCompare(b.title_id||'');
    default:return (a.name||'').localeCompare(b.name||'');
   }
  });
  if(!all.length){
   const empty=el('div',undefined,'empty');empty.append(el('h3','No packages published yet'),el('p','Add your package folder or cloud storage source in Settings > Storage.'));
   const link=el('a','Open Storage');link.href='/admin?tab=storage';empty.append(link);viewHost.append(empty);return;
  }
  if(!list.length){viewHost.append(el('p','No matches. Try another search or clear the filters.','empty'));return;}

  if(viewMode==='table'){
   const wrap=el('div',undefined,'table-wrap'),tbl=el('table',undefined,'sonarr-table');
   tbl.innerHTML='<thead><tr><th>Game</th><th>Title ID</th><th>Year</th><th>Type</th><th>Version</th><th>Size</th><th>Actions</th></tr></thead>';
   const tb=el('tbody');
   for(const g of list){
    const tr=el('tr');
    const tdGame=el('td'),gameBox=el('div',undefined,'table-game'),img=el('img',undefined,'table-thumb');
    img.src=safeURL(g.cover_url)||'/fallback.svg';img.loading='lazy';img.alt=g.name;img.onerror=()=>{img.onerror=null;img.src='/fallback.svg'};
    const titleBtn=button(g.name,()=>openGame(g),'table-title');
    gameBox.append(img,titleBtn);tdGame.append(gameBox);
    const tdType=el('td');tdType.append(el('span',g.package_type,'badge type-'+(g.package_type||'unknown')));
    const tdAct=el('td'),actBox=el('div',undefined,'table-actions');
    actBox.append(button('Copy URL',()=>copy(g.package_url),'icon-btn'));
    if(signedIn){
     const fav=button(g.is_favorite?'★':'☆',async()=>toggleFav(g,draw),'icon-btn fav');fav.setAttribute('aria-pressed',String(Boolean(g.is_favorite)));
     const exc=button('⊘',async()=>toggleExc(g,draw),'icon-btn exc');exc.setAttribute('aria-pressed',String(Boolean(g.is_excluded)));
     actBox.append(fav,exc);
    }
    tdAct.append(actBox);
    tr.append(tdGame,el('td',g.title_id||'Homebrew'),el('td',gameReleaseYear(g)||'—'),tdType,el('td',g.version||'—'),el('td',formatSize(g.size)),tdAct);
    tb.append(tr);
   }
   tbl.append(tb);wrap.append(tbl);viewHost.append(wrap);return;
  }

  if(viewMode==='overview'){
   const ov=el('div',undefined,'overview-list');
   for(const g of list){
    const row=el('article',undefined,'overview-card'),img=el('img',undefined,'overview-cover');
    img.src=safeURL(g.cover_url)||'/fallback.svg';img.loading='lazy';img.alt=g.name;img.onerror=()=>{img.onerror=null;img.src='/fallback.svg'};
    const body=el('div',undefined,'overview-body'),head=el('div',undefined,'overview-head');
    head.append(el('span',g.package_type,'badge type-'+(g.package_type||'unknown')),el('h3',g.name),el('small',`${g.title_id||'Homebrew'} · ${gameReleaseYear(g)||''} · v${g.version||'—'} · ${formatSize(g.size)}`));
    const acts=el('div',undefined,'overview-actions');
    acts.append(button('Details',()=>openGame(g),'primary'),button('Copy URL',()=>copy(g.package_url)));
    body.append(head,el('p',g.igdb?.summary||'No description available.','overview-summary'),acts);
    row.append(img,body);ov.append(row);
   }
   viewHost.append(ov);return;
  }

  const grid=el('div',undefined,'grid');
  for(const g of list){
   const card=button('',()=>openGame(g),'card'),poster=el('div',undefined,'card-poster'),img=el('img');
   img.src=safeURL(g.cover_url)||'/fallback.svg';img.loading='lazy';img.alt=g.name;img.onerror=()=>{img.onerror=null;img.src='/fallback.svg'};
   poster.append(img);
   const strip=el('div',`${(g.package_type||'pkg').toUpperCase()} · ${formatSize(g.size)}`,`card-status-strip type-${g.package_type||'unknown'}`);
   const text=el('div',undefined,'card-body');
   const yr=gameReleaseYear(g);
   text.append(el('h3',g.name),el('small',`${g.title_id||'Homebrew'}${yr?' · '+yr:''} · v${g.version||'—'}`,'card-sub'));
   card.append(poster,strip,text);
   const item=el('article',undefined,'library-item');item.append(card);
   if(signedIn){
    const favorite=button('',async()=>toggleFav(g,paintFavorite),'favorite-toggle');
    function paintFavorite(){favorite.textContent=g.is_favorite?'★':'☆';favorite.setAttribute('aria-pressed',String(Boolean(g.is_favorite)))}
    paintFavorite();item.append(favorite);
    const exclude=button('',async()=>toggleExc(g,paintExcluded),'exclude-toggle');
    function paintExcluded(){exclude.textContent='⊘';exclude.setAttribute('aria-pressed',String(Boolean(g.is_excluded)))}
    paintExcluded();item.append(exclude);
   }
   grid.append(item);
  }
  viewHost.append(grid);
 }
 for(const i of [search,sort,genreSel,devSel,pubSel,modeSel,type,statusFilter])i.addEventListener('input',draw);
 draw();
 let refreshing=false,wasRunning=false;async function refresh(){if(refreshing)return;refreshing=true;try{const j=await api('library/status','GET',undefined,true);const dot=document.querySelector('#games-scan-dot');if(dot)dot.hidden=!j.running;if(j.packages!==all.length||(wasRunning&&!j.running)){cats=await api('library','GET',undefined,true);unpack();if(!document.body.classList.contains('details-open'))draw()}wasRunning=j.running}catch(e){notify(e.message,true)}finally{refreshing=false}}
 await refresh();setInterval(refresh,2000);
}
async function login(){
 document.body.classList.add('auth-screen');
 heading.textContent='';
 const qs=new URLSearchParams(location.search);
 const nextUrl=['/activate','/consoles','/saves','/library','/admin'].includes(qs.get('next'))?qs.get('next'):'/admin';
 if(qs.has('expired'))notify('Your session has expired. Please sign in again.',true);
 if(qs.has('restart'))notify('Settings saved. Restart the server to apply the new listeners. You can sign in here to finish the first scan.');
 if(qs.has('error')){
  const emap={account_inactive:'Account inactive: email was not confirmed within 7 days. Reactivate it at /recovery.',oauth_state:'Google sign-in state expired. Please try again.',oauth_cancelled:'Google sign-in was cancelled.'};
  notify(emap[qs.get('error')]||('Sign-in failed: '+qs.get('error')),true);
 }

 // Animated floating game covers backdrop (uses public local cover URLs only)
 let backdrop=document.querySelector('.auth-backdrop');
 if(!backdrop){
  backdrop=el('div',undefined,'auth-backdrop');
  backdrop.setAttribute('aria-hidden','true');
  const vignette=el('div',undefined,'auth-vignette');
  const orb1=el('div',undefined,'auth-orb auth-orb-1');
  const orb2=el('div',undefined,'auth-orb auth-orb-2');
  const grid=el('div',undefined,'auth-cover-grid');
  backdrop.append(grid,orb1,orb2,vignette);
  document.body.prepend(backdrop);
  fetch('/api/v1/auth/wallpapers').then(r=>r.ok?r.json():[]).then(urls=>{
   if(!Array.isArray(urls)||!urls.length)return;
   const cols=5;
   for(let c=0;c<cols;c++){
    const col=el('div',undefined,'auth-cover-col '+(c%2===0?'dir-up':'dir-down'));
    const track=el('div',undefined,'auth-cover-track');
    const items=[];
    for(let i=0;i<6;i++)items.push(urls[(c*3+i)%urls.length]);
    for(const u of [...items,...items]){
     const safe=safeURL(u);if(!safe)continue;
     const img=el('img',undefined,'auth-cover-tile');
     img.src=safe;img.loading='lazy';img.alt='';
     img.onerror=()=>{img.style.visibility='hidden'};
     track.append(img);
    }
    col.append(track);grid.append(col);
   }
  }).catch(()=>{});
 }

 let providers={users_enabled:false,google_enabled:false,allow_registration:false};
 try{providers=await fetch('/api/v1/auth/providers').then(r=>r.json())}catch{}

 const card=el('div',undefined,'auth-card');
 const brandHead=el('div',undefined,'auth-brand');
 const iconWrap=el('span',undefined,'brand-icon auth-icon');
 const iconImg=el('img');iconImg.src='/playarr-icon.png';iconImg.width=120;iconImg.height=120;iconImg.alt='Playarr';
 iconWrap.append(iconImg);
 brandHead.append(iconWrap,el('h1','Playarr','auth-title'),el('p','Your PS4 Game Library & Cloud Saves','auth-subtitle'));
 card.append(brandHead);

 const showRegisterTab=Boolean(providers.allow_registration);
 const tabBar=el('div',undefined,'auth-tabs');
 const tabLogin=el('button',t('login.tab_login','Sign In'),'auth-tab active');tabLogin.type='button';
 const tabReg=el('button',t('login.tab_register','Register'),'auth-tab');tabReg.type='button';
 tabBar.append(tabLogin);
 if(showRegisterTab)tabBar.append(tabReg);
 if(showRegisterTab)card.append(tabBar);

 // Helper for image-based math CAPTCHA (no text question exposed in DOM)
 let activeCaptchaId='';
 function makeCaptchaWidget(){
  const box=el('div',undefined,'captcha-box');
  const row=el('div',undefined,'captcha-row');
  const img=el('img',undefined,'captcha-img');img.alt='Security check';
  const refBtn=button('↻',()=>refresh(),'icon-btn captcha-refresh');
  refBtn.title='New captcha image';
  const ans=el('input',undefined,'captcha-input');
  ans.type='text';ans.inputMode='numeric';ans.maxLength=4;ans.required=true;
  ans.placeholder='Answer';ans.autocomplete='off';ans.setAttribute('aria-label','Captcha answer');
  row.append(img,refBtn,ans);
  const lbl=el('span','Solve the math image to verify you are human','captcha-label');
  box.append(lbl,row);
  async function refresh(){
   ans.value='';
   try{
    const res=await fetch('/api/v1/auth/captcha',{cache:'no-store'});
    if(!res.ok)return;
    const d=await res.json();
    activeCaptchaId=d.id||'';
    img.src=d.image_url+'?t='+Date.now();
   }catch{}
  }
  return {box,ans,refresh,getId:()=>activeCaptchaId};
 }
 const loginCap=makeCaptchaWidget();
 const regCap=makeCaptchaWidget();

 // Tab 1: Manual Sign In form
 const loginForm=el('form',undefined,'auth-form');
 const user=field(loginForm,providers.users_enabled?t('login.user_label','Username or email'):t('login.admin_label','Administrator username'),'','text');
 const pass=field(loginForm,t('login.password','Password'),'','password');
 user.autocomplete='username';pass.autocomplete='current-password';user.required=true;pass.required=true;
 loginForm.append(loginCap.box);
 const loginBtn=el('button',t('login.submit','Sign In'),'primary auth-submit');loginBtn.type='submit';
 loginForm.append(loginBtn);
 loginForm.onsubmit=async e=>{
  e.preventDefault();loginBtn.disabled=true;
  try{
   const b=await api('auth/login','POST',{
    username:user.value,password:pass.value,
    captcha_id:loginCap.getId(),captcha_answer:loginCap.ans.value.trim()
   });
   csrf=b.csrf;
   if(qs.has('first')){try{await api('scan','POST',{force:false})}catch(ex){if(!ex.message.includes('already running'))throw ex}}
   location.href=b.role==='user'?(nextUrl==='/admin'?'/consoles':nextUrl):nextUrl;
  }catch(err){
   notify(err.message,true);
   await loginCap.refresh();
  }finally{loginBtn.disabled=false}
 };

 // Tab 2: Manual Registration form
 const regForm=el('form',undefined,'auth-form');regForm.hidden=true;
 const rName=field(regForm,t('login.reg_name','Display name'),'','text');rName.required=true;
 const rEmail=field(regForm,t('login.reg_email','Email address'),'','email');rEmail.required=true;rEmail.autocomplete='email';
 const rPass=field(regForm,t('login.reg_pass','Password (min 12 chars)'),'','password');rPass.required=true;rPass.autocomplete='new-password';
 const rInvite=field(regForm,t('login.reg_invite','Invite code (optional)'),qs.get('invite')||'','text');rInvite.placeholder='PLYR-XXXX-XXXX';
 regForm.append(regCap.box);
 const regBtn=el('button',t('login.reg_submit','Create Account'),'primary auth-submit');regBtn.type='submit';
 regForm.append(regBtn);
 regForm.onsubmit=async e=>{
  e.preventDefault();regBtn.disabled=true;
  try{
   const b=await api('auth/register','POST',{
    name:rName.value.trim(),email:rEmail.value.trim(),password:rPass.value,
    invite_code:rInvite.value.trim(),
    captcha_id:regCap.getId(),captcha_answer:regCap.ans.value.trim()
   });
   csrf=b.csrf;
   location.href=nextUrl==='/admin'?'/consoles':nextUrl;
  }catch(err){
   notify(err.message,true);
   await regCap.refresh();
  }finally{regBtn.disabled=false}
 };

 function switchTab(which){
  const isLogin=which==='login';
  tabLogin.classList.toggle('active',isLogin);
  tabReg.classList.toggle('active',!isLogin);
  loginForm.hidden=!isLogin;
  regForm.hidden=isLogin;
  if(isLogin)loginCap.refresh();else regCap.refresh();
 }
 tabLogin.onclick=()=>switchTab('login');
 tabReg.onclick=()=>switchTab('register');
 if((qs.get('tab')==='register'||qs.has('invite'))&&showRegisterTab)switchTab('register');
 else await loginCap.refresh();

 card.append(loginForm,regForm);

 // Google OAuth buttons placed cleanly below the form (auto-creates account if new)
 if(providers.google_enabled){
  const target=encodeURIComponent(nextUrl==='/admin'?'/consoles':nextUrl);
  const gHref='/api/v1/auth/google/start?next='+target;
  card.append(el('div',t('login.or_google','or continue with Google'),'login-divider'));
  const gRow=el('div',undefined,'google-actions');
  const gLogin=el('a',undefined,'google-btn');gLogin.href=gHref;
  gLogin.append(el('span','G','google-g'),el('span',t('login.google_in','Login with Google')));
  const gReg=el('a',undefined,'google-btn google-btn-alt');gReg.href=gHref;
  gReg.append(el('span','G','google-g'),el('span',t('login.google_reg','Register with Google')));
  gRow.append(gLogin,gReg);
  card.append(gRow);
  card.append(el('p',t('login.google_hint','New Google accounts are created automatically on first sign-in.'),'auth-hint'));
 }
 const recLinkWrap=el('div',undefined,'auth-recovery-row');
 const recLink=el('a',t('login.forgot_activate','Forgot to activate your account?'),'auth-recovery-link');
 recLink.href='/recovery';
 const sepDot=el('span',' · ','muted');
 const contactLink=el('a',t('login.contact_cta','Suggestions or bugs? Contact us'),'auth-recovery-link');
 contactLink.href='/contact';
 recLinkWrap.append(recLink,sepDot,contactLink);
 card.append(recLinkWrap);
 // Mount 2-column stage with the ingenious GoldHEN Setup Guide CTA before/beside Login
 const stage=el('div',undefined,'auth-stage');
 document.body.classList.add('auth-stage-wide');
 if(typeof window.playarrBuildLoginCTA==='function'){
  try{
   const ctaCard=await window.playarrBuildLoginCTA();
   stage.append(ctaCard);
  }catch{}
 }
 stage.append(card);
 content.append(stage);
}

function attachAuthBackdrop(){
 let backdrop=document.querySelector('.auth-backdrop');
 if(backdrop)return;
 backdrop=el('div',undefined,'auth-backdrop');
 backdrop.setAttribute('aria-hidden','true');
 const vignette=el('div',undefined,'auth-vignette');
 const orb1=el('div',undefined,'auth-orb auth-orb-1');
 const orb2=el('div',undefined,'auth-orb auth-orb-2');
 const grid=el('div',undefined,'auth-cover-grid');
 backdrop.append(grid,orb1,orb2,vignette);
 document.body.prepend(backdrop);
 fetch('/api/v1/auth/wallpapers').then(r=>r.ok?r.json():[]).then(urls=>{
  if(!Array.isArray(urls)||!urls.length)return;
  for(let c=0;c<5;c++){
   const col=el('div',undefined,'auth-cover-col '+(c%2===0?'dir-up':'dir-down'));
   const track=el('div',undefined,'auth-cover-track');
   const items=[];for(let i=0;i<6;i++)items.push(urls[(c*3+i)%urls.length]);
   for(const u of [...items,...items]){
    const safe=safeURL(u);if(!safe)continue;
    const img=el('img',undefined,'auth-cover-tile');img.src=safe;img.loading='lazy';img.alt='';
    img.onerror=()=>{img.style.visibility='hidden'};
    track.append(img);
   }
   col.append(track);grid.append(col);
  }
 }).catch(()=>{});
}

async function contactPage(){
 document.body.classList.add('auth-screen');
 attachAuthBackdrop();
 heading.textContent=t('contact.page_title','Contact Playarr');
 const card=el('div',undefined,'auth-card');
 card.style.maxWidth='560px';
 card.append(el('h2',t('contact.heading','Want to get involved?')));
 const sub=el('p',t('contact.subtitle','Do you have suggestions? Found a bug? Use GitHub or leave us a message — it goes straight to the administrator email.'),'auth-hint');
 sub.style.textAlign='left';sub.style.marginBottom='14px';
 card.append(sub);

 const ghRow=el('div',undefined,'row');ghRow.style.gap='8px';ghRow.style.flexWrap='wrap';ghRow.style.marginBottom='16px';
 const ghSrv=el('a',t('contact.gh_server','GitHub Server Issues →'),'button-link');ghSrv.href='https://github.com/matrixn/PS4-Games-Server/issues/new';ghSrv.target='_blank';ghSrv.rel='noopener';
 const ghCli=el('a',t('contact.gh_client','GitHub PS4 Client Issues →'),'button-link');ghCli.href='https://github.com/matrixn/PS4-Games-Installer/issues/new';ghCli.target='_blank';ghCli.rel='noopener';
 ghRow.append(ghSrv,ghCli);
 card.append(ghRow);

 const form=el('form',undefined,'auth-form');
 const catLbl=el('label',t('contact.topic','Topic'));const catSel=el('select');
 for(const [v,l] of [['suggestion',t('contact.topic_suggestion','Suggestion / Feature Idea')],['bug',t('contact.topic_bug','Bug Report')],['get_involved',t('contact.topic_involved','Want to Get Involved')],['other',t('contact.topic_other','Other Message')]]){
  const o=el('option',l);o.value=v;catSel.append(o);
 }
 catLbl.append(catSel);form.append(catLbl);
 const nameIn=field(form,t('contact.name','Your name (optional)'),'','text');
 const emailIn=field(form,t('contact.email','Your email (optional, for a reply)'),'','email');
 const msgLbl=el('label',t('contact.message','Message'));
 const msgIn=document.createElement('textarea');
 msgIn.rows=5;msgIn.required=true;msgIn.minLength=10;msgIn.maxLength=3000;
 msgIn.placeholder=t('contact.message_ph','Tell us your idea, bug steps, or how you would like to contribute...');
 msgIn.style.width='100%';msgIn.style.resize='vertical';
 msgLbl.append(msgIn);form.append(msgLbl);

 let activeCapId='';
 const capBox=el('div',undefined,'captcha-box');
 const capRow=el('div',undefined,'captcha-row');
 const capImg=document.createElement('img');capImg.alt='Security captcha';capImg.className='captcha-img';
 const capRef=el('button','↻','icon-btn');capRef.type='button';capRef.title='Refresh captcha';
 const capAns=el('input');capAns.type='text';capAns.placeholder=t('login.captcha_placeholder','Answer');capAns.required=true;capAns.style.maxWidth='120px';
 async function loadCap(){
  try{
   const r=await fetch('/api/v1/auth/captcha');const d=await r.json();
   activeCapId=d.id;capImg.src='/api/v1/auth/captcha/'+encodeURIComponent(d.id)+'.png?t='+Date.now();capAns.value='';
  }catch{}
 }
 capRef.onclick=loadCap;
 capRow.append(capImg,capAns,capRef);
 capBox.append(capRow);
 form.append(capBox);
 await loadCap();

 const sendBtn=el('button',t('contact.send','Send Message'),'primary auth-submit');sendBtn.type='submit';
 const statusBox=el('div');statusBox.style.marginTop='10px';
 form.append(sendBtn,statusBox);

 form.onsubmit=async e=>{
  e.preventDefault();sendBtn.disabled=true;statusBox.replaceChildren();
  try{
   const r=await fetch('/api/v1/contact',{
    method:'POST',headers:{'Content-Type':'application/json'},
    body:JSON.stringify({name:nameIn.value.trim(),email:emailIn.value.trim(),category:catSel.value,message:msgIn.value.trim(),captcha_id:activeCapId,captcha_answer:capAns.value.trim()})
   });
   const d=await r.json().catch(()=>({}));
   if(!r.ok)throw new Error(d.error||'Failed to send message');
   statusBox.append(el('p',t('contact.sent_ok','Thank you! Your message has been sent to the administrator.'),'success'));
   msgIn.value='';nameIn.value='';emailIn.value='';
   await loadCap();
  }catch(err){
   statusBox.append(el('p',err.message,'error'));
   await loadCap();
  }finally{sendBtn.disabled=false}
 };

 const backRow=el('div',undefined,'auth-recovery-row');backRow.style.marginTop='14px';
 const backLink=el('a',t('contact.back','← Back to Playarr'),'auth-recovery-link');backLink.href='/';
 backRow.append(backLink);
 card.append(form,backRow);
 content.append(card);
}

async function verifyPage(){
 document.body.classList.add('auth-screen');
 heading.textContent='';
 attachAuthBackdrop();
 const token=new URLSearchParams(location.search).get('token')||'';
 const card=el('div',undefined,'auth-card');
 card.append(el('h1','Account Activation','auth-title'));
 if(!token){
  card.append(el('p','Missing activation token.','auth-subtitle'),el('a','Go to Account Recovery →','google-btn'));
  card.lastChild.href='/recovery';
  content.append(card);return;
 }
 try{
  const res=await fetch('/api/v1/auth/verify?token='+encodeURIComponent(token));
  const data=await res.json();
  if(!res.ok)throw Error(data.error||'Invalid or expired activation link.');
  card.append(el('p',`✓ Your account (${data.email}) is now verified and active!`,'success'));
  const btn=el('a','Sign In Now','primary auth-submit');btn.style.display='block';btn.style.textAlign='center';btn.style.textDecoration='none';btn.href='/login';
  card.append(btn);
 }catch(err){
  card.append(el('p',err.message,'error'));
  const rec=el('a','Request New Activation Code →','google-btn');rec.href='/recovery';rec.style.marginTop='12px';
  card.append(rec);
 }
 content.append(card);
}

async function recoveryPage(){
 document.body.classList.add('auth-screen');
 heading.textContent='';
 attachAuthBackdrop();
 const card=el('div',undefined,'auth-card');
 const head=el('div',undefined,'auth-brand');
 head.append(el('h1','Account Recovery','auth-title'),el('p','Enter your email address to receive a new activation code by email','auth-subtitle'));
 card.append(head);

 let activeCapId='';
 const capBox=el('div',undefined,'captcha-box');
 const capRow=el('div',undefined,'captcha-row');
 const capImg=el('img',undefined,'captcha-img');capImg.alt='Security check';
 const capRef=button('↻',()=>refreshCap(),'icon-btn captcha-refresh');
 const capAns=el('input',undefined,'captcha-input');capAns.type='text';capAns.inputMode='numeric';capAns.maxLength=4;capAns.required=true;capAns.placeholder='Answer';
 capRow.append(capImg,capRef,capAns);
 capBox.append(el('span','Solve the math image to verify you are human','captcha-label'),capRow);
 async function refreshCap(){
  capAns.value='';
  try{
   const res=await fetch('/api/v1/auth/captcha',{cache:'no-store'});
   if(!res.ok)return;
   const d=await res.json();activeCapId=d.id||'';capImg.src=d.image_url+'?t='+Date.now();
  }catch{}
 }
 await refreshCap();

 const reqForm=el('form',undefined,'auth-form');
 const rEmail=field(reqForm,'Account email address','','email');rEmail.required=true;
 reqForm.append(capBox);
 const statusMsg=el('p','','auth-hint');
 const reqBtn=el('button','Send New Code','primary auth-submit');reqBtn.type='submit';
 reqForm.append(reqBtn,statusMsg);

 reqForm.onsubmit=async e=>{
  e.preventDefault();reqBtn.disabled=true;statusMsg.className='auth-hint';statusMsg.textContent='';
  try{
   const email=rEmail.value.trim();
   const r=await fetch('/api/v1/auth/recovery/request',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({email,captcha_id:activeCapId,captcha_answer:capAns.value.trim()})});
   const d=await r.json();
   if(!r.ok){statusMsg.className='auth-hint error';statusMsg.textContent=d.error||'Failed';await refreshCap();return;}
   statusMsg.className='auth-hint success';statusMsg.textContent=d.message||'Code sent. Check your email and open the link to confirm your code.';
   await refreshCap();
  }catch(err){statusMsg.className='auth-hint error';statusMsg.textContent=err.message;await refreshCap();}
  finally{reqBtn.disabled=false}
 };
 const linksWrap=el('div',undefined,'auth-recovery-row');
 const back=el('a','← Back to Sign In','auth-recovery-link');back.href='/login';
 linksWrap.append(back);
 card.append(reqForm,linksWrap);
 content.append(card);
}

async function confirmCodePage(){
 document.body.classList.add('auth-screen');
 heading.textContent='';
 attachAuthBackdrop();
 const qs=new URLSearchParams(location.search);
 const card=el('div',undefined,'auth-card');
 const head=el('div',undefined,'auth-brand');
 head.append(el('h1','Confirm Activation Code','auth-title'),el('p','Enter your email address and the 8-character code you received','auth-subtitle'));
 card.append(head);

 const confForm=el('form',undefined,'auth-form');
 const cEmail=field(confForm,'Account email address',qs.get('email')||'','email');cEmail.required=true;
 const cCode=field(confForm,'Activation code (ABCD-1234)','','text');cCode.required=true;
 cCode.classList.add('code-input');cCode.maxLength=9;cCode.placeholder='ABCD-1234';
 cCode.oninput=()=>{const raw=cCode.value.toUpperCase().replace(/[^A-Z0-9]/g,'').slice(0,8);cCode.value=raw.length>4?raw.slice(0,4)+'-'+raw.slice(4):raw};
 const statusMsg=el('p','','auth-hint');
 const cBtn=el('button','Activate Account','primary auth-submit');cBtn.type='submit';
 confForm.append(cBtn,statusMsg);

 confForm.onsubmit=async e=>{
  e.preventDefault();cBtn.disabled=true;statusMsg.className='auth-hint';statusMsg.textContent='';
  try{
   const r=await fetch('/api/v1/auth/recovery/confirm',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({email:cEmail.value.trim(),code:cCode.value.trim()})});
   const d=await r.json();
   if(!r.ok){statusMsg.className='auth-hint error';statusMsg.textContent=d.error||'Activation failed';return;}
   statusMsg.className='auth-hint success';statusMsg.textContent=d.message||'Account activated!';
   notify(d.message||'Account activated!');
   setTimeout(()=>{location.href='/login'},1400);
  }catch(err){statusMsg.className='auth-hint error';statusMsg.textContent=err.message}
  finally{cBtn.disabled=false}
 };
 const linksWrap=el('div',undefined,'auth-recovery-row');
 linksWrap.style.display='flex';linksWrap.style.flexDirection='column';linksWrap.style.gap='8px';linksWrap.style.alignItems='center';
 const needCode=el('a','Need a new activation code?','auth-recovery-link');needCode.href='/recovery';
 const back=el('a','← Back to Sign In','auth-recovery-link');back.href='/login';
 linksWrap.append(needCode,back);
 card.append(confForm,linksWrap);
 content.append(card);
}

let sessionExpiryTimer=null,sessionExpiresMs=0;
function scheduleSessionExpiry(session){
 if(sessionExpiryTimer){clearTimeout(sessionExpiryTimer);sessionExpiryTimer=null}
 if(!session||!session.expires_at)return;
 sessionExpiresMs=Date.parse(session.expires_at);
 if(!Number.isFinite(sessionExpiresMs))return;
 const delay=sessionExpiresMs-Date.now();
 if(delay<=0){location.href='/login?expired=1';return}
 sessionExpiryTimer=setTimeout(()=>{location.href='/login?expired=1'},Math.min(delay,2147483647));
}
document.addEventListener('visibilitychange',()=>{
 if(!document.hidden&&sessionExpiresMs&&Date.now()>=sessionExpiresMs&&location.pathname!=='/login'&&location.pathname!=='/setup'){
  location.href='/login?expired=1';
 }
});
function renderVerificationBanner(session){
 const old=document.querySelector('#verify-banner');
 if(old)old.remove();
 if(!session||!session.user||!session.user.id||session.user.id==='admin'||session.user.email_verified!==false)return;
 const days=Number(session.user.days_left)||0;
 const bar=el('div',undefined,'verify-banner');bar.id='verify-banner';
 const txt=days>0?`⚠ Your email (${session.user.email}) is not confirmed yet. You have ${days} day(s) left before this account becomes inactive.`:`⚠ Your email confirmation grace period has expired. Please activate your account now.`;
 bar.append(el('span',txt));
 const acts=el('div',undefined,'row-actions');
 acts.append(button('Resend Email',async()=>{
  await api('auth/resend-verification','POST',{});
  notify('Activation email resent! Check your inbox.');
 },'icon-btn'));
 const codeLink=el('a','Enter Code','icon-btn');codeLink.href='/confirm-code'+(session.user.email?'?email='+encodeURIComponent(session.user.email):'');
 acts.append(codeLink);
 bar.append(acts);
 const mainWrap=document.querySelector('.main-wrap');
 if(mainWrap)mainWrap.prepend(bar);
}
function applyRoleChrome(session){
 scheduleSessionExpiry(session);
 renderVerificationBanner(session);
 const isAdmin=!session?.user||session.user.role==='admin'||!session.user.id;
 window._playarrIsAdmin=isAdmin;
 for(const nav of ['tags','videos','feeds','storage','folders','cloud','scanning','metadata','general','status','tasks','audit','clients','analytics','downloads','logs','users','settings-gear']){
  const a=document.querySelector(`[data-nav="${nav}"]`);
  if(a)a.hidden=!isAdmin;
 }
 const navSub=document.querySelector('.sidebar-nav .nav-sub');
 if(navSub)navSub.hidden=!isAdmin;
 document.querySelectorAll('.sidebar-nav .nav-group-label').forEach((lbl,i)=>{
  if(i>=1)lbl.hidden=!isAdmin;
 });
}
async function savesPage(){
 setActiveNav('saves');
 heading.textContent=t('nav.saves','Save Backups');
 const session=await api('auth/session');csrf=session.csrf;applyRoleChrome(session);
 document.querySelector('#logout').hidden=false;
 const list=await api('saves');
 const panel=el('div',undefined,'panel');
 if(!list.length){
  panel.append(el('h2','No save backups yet'),el('p','Upload save backups from Installed Games (/consoles) or sync from your PS4 console.','muted'));
  content.append(panel);return;
 }
 const tbl=el('table',undefined,'sonarr-table');
 tbl.innerHTML='<thead><tr><th>Game</th><th>Title ID</th><th>File</th><th>Uploaded</th><th>Size</th><th>Hash</th><th>Actions</th></tr></thead>';
 const tb=el('tbody');
 for(const sv of list){
  const tr=el('tr');
  const da=el('td');const aw=el('div',undefined,'row-actions');
  const dl=el('a','↓ Download','icon-btn');dl.href='/api/v1/saves/download?id='+encodeURIComponent(sv.id);
  aw.append(dl,button('Delete',async()=>{
   if(!confirm('Delete this save backup?'))return;
   await api('saves?id='+encodeURIComponent(sv.id),'DELETE');
   tr.remove();notify('Backup deleted.');
  },'icon-btn'));
  da.append(aw);
  tr.append(el('td',sv.game_name||sv.title_id),el('td',sv.title_id),el('td',sv.file_name,'pkg-path'),el('td',new Date(sv.uploaded_at).toLocaleString()),el('td',formatSize(sv.size)),el('td',(sv.save_hash||'').slice(0,12),'pkg-path'),da);
  tb.append(tr);
 }
 tbl.append(tb);panel.append(tbl);content.append(panel);
}
async function activatePage(){
 setActiveNav('activate');
 heading.textContent=t('nav.activate','Activate Console');
 const session=await api('auth/session');csrf=session.csrf;applyRoleChrome(session);
 document.querySelector('#logout').hidden=false;
 const card=el('form',undefined,'panel narrow activate-card');
 card.append(
  el('h2','Link your PS4 Console'),
  el('p','Open Playarr on your PS4 → Options → Link Console / Account, then enter the 8-character code displayed on your TV.','muted')
 );
 const codeInput=field(card,'Pairing code (e.g. ABCD-1234)','','text');
 codeInput.classList.add('code-input');codeInput.maxLength=9;codeInput.placeholder='ABCD-1234';codeInput.autocomplete='off';
 codeInput.oninput=()=>{
  const raw=codeInput.value.toUpperCase().replace(/[^A-Z0-9]/g,'').slice(0,8);
  codeInput.value=raw.length>4?raw.slice(0,4)+'-'+raw.slice(4):raw;
 };
 const devName=field(card,'Console nickname (optional)','Living Room PS4','text');
 const btn=el('button','Link Console','primary');card.append(btn);
 card.onsubmit=async e=>{
  e.preventDefault();
  try{
   const res=await api('device/activate','POST',{code:codeInput.value.trim(),device_name:devName.value.trim()});
   notify(`Console "${res.device_name}" linked! Your PS4 will confirm automatically within 5 seconds.`);
   setTimeout(()=>{location.href='/consoles'},1500);
  }catch(err){notify(err.message,true)}
 };
 content.append(card);
}

async function consolesPage(){
 setActiveNav('consoles');
 heading.textContent=t('nav.consoles','Consoles');
 const session=await api('auth/session');csrf=session.csrf;applyRoleChrome(session);
 document.querySelector('#logout').hidden=false;
 const bar=el('div',undefined,'row');bar.style.marginBottom='16px';
 bar.append(
  button('+ Link New Console',()=>{location.href='/activate'},'primary'),
  button('⟳ Refresh',()=>{location.reload()})
 );
 content.append(bar);
 const consoles=await api('consoles');
 if(!consoles.length){
  const empty=el('div',undefined,'panel');
  empty.append(el('h2','No linked consoles yet'),el('p','Pair your PS4 using the pairing code in Playarr → Options → Link Console / Account, then activate it at /activate.','muted'));
  content.append(empty);return;
 }
 const saveBadge=(st)=>{
  const map={
   synced:['Synced','save-badge synced'],
   needs_backup:['Needs Backup','save-badge warn'],
   remote_newer:['Cloud Newer','save-badge info'],
   no_backup:['No Backup','save-badge none']
  };
  const [lbl,cls]=map[st]||[st,'save-badge none'];
  return el('span',lbl,cls);
 };
 for(const con of consoles){
  const card=el('div',undefined,'panel console-card');
  const ch=el('div',undefined,'console-head');
  const info=el('div');
  info.append(el('h2',con.name||con.id));
  const metaTxt=`ID: ${con.id} · Owner: ${con.user_email||con.user_id} · FW: ${con.firmware||'—'} · App: ${con.app_version||'—'} · Last seen: ${con.last_seen?new Date(con.last_seen).toLocaleString():'Never'}`;
  info.append(el('p',metaTxt,'muted'));
  const acts=el('div',undefined,'row-actions');
  acts.append(el('span',`${con.installed_count||0} games`,'info-chip blue'));
  if(con.needs_backup_count)acts.append(el('span',`${con.needs_backup_count} need backup`,'save-badge warn'));
  acts.append(button('Unlink',async()=>{
   if(!confirm(`Unlink console "${con.name||con.id}"?`))return;
   await api('consoles?id='+encodeURIComponent(con.id),'DELETE');
   notify('Console unlinked.');location.reload();
  },'danger'));
  ch.append(info,acts);card.append(ch);

  const games=con.installed||[];
  if(!games.length){
   card.append(el('p','No installed games synced from this console yet.','muted'));
  }else{
   const tbl=el('table',undefined,'sonarr-table');
   tbl.innerHTML='<thead><tr><th>Game</th><th>Title ID</th><th>Version</th><th>Size</th><th>Save Status</th><th>Last Backup</th><th>Actions</th></tr></thead>';
   const tb=el('tbody');
   for(const g of games){
    const tr=el('tr');
    const tdSave=el('td');tdSave.append(saveBadge(g.backup_status));
    if(g.save_size)tdSave.append(el('div',`${formatSize(g.save_size)} · ${g.save_files||0} files`,'pkg-path'));
    const tdLast=el('td',g.last_backup_at?new Date(g.last_backup_at).toLocaleString():'—');
    const tdAct=el('td');
    const aw=el('div',undefined,'row-actions');
    const uploadBtn=button('↑ Upload Save',()=>{
     const inp=document.createElement('input');inp.type='file';
     inp.onchange=async()=>{
      if(!inp.files||!inp.files[0])return;
      const fd=new FormData();
      fd.append('title_id',g.title_id);fd.append('game_name',g.name||g.title_id);
      fd.append('device_id',con.id);if(g.save_hash)fd.append('save_hash',g.save_hash);
      if(g.save_updated_at)fd.append('source_modified_at',g.save_updated_at);
      fd.append('file',inp.files[0]);
      const r=await fetch('/api/v1/saves/upload',{method:'POST',headers:{'X-CSRF-Token':csrf},body:fd});
      if(!r.ok){notify('Upload failed: '+(await r.text()),true);return;}
      notify(`Save backup uploaded for ${g.name||g.title_id}!`);
      location.reload();
     };
     inp.click();
    },'icon-btn');
    aw.append(uploadBtn);
    if(g.backup_count>0){
     aw.append(button(`Backups (${g.backup_count})`,async()=>{
      const list=await api('saves?title_id='+encodeURIComponent(g.title_id));
      const d=el('dialog',undefined,'hero-dialog inspect-dialog');
      const dh=el('div',undefined,'inspect-head');
      dh.append(el('h3',`${g.name||g.title_id} — Save Backups`),button('✕',()=>d.close(),'icon-btn'));
      d.append(dh);
      const db=el('div',undefined,'inspect-body');
      const st=el('table',undefined,'sonarr-table');
      st.innerHTML='<thead><tr><th>File</th><th>Uploaded</th><th>Size</th><th>Hash</th><th>Action</th></tr></thead>';
      const stb=el('tbody');
      for(const sv of list){
       const sr=el('tr');
       const da=el('td');const daw=el('div',undefined,'row-actions');
       const dl=el('a','↓ Download','icon-btn');dl.href='/api/v1/saves/download?id='+encodeURIComponent(sv.id);
       daw.append(dl,button('Delete',async()=>{
        if(!confirm('Delete this save backup?'))return;
        await api('saves?id='+encodeURIComponent(sv.id),'DELETE');
        sr.remove();notify('Backup deleted.');
       },'icon-btn'));
       da.append(daw);
       sr.append(el('td',sv.file_name),el('td',new Date(sv.uploaded_at).toLocaleString()),el('td',formatSize(sv.size)),el('td',(sv.save_hash||'').slice(0,12),'pkg-path'),da);
       stb.append(sr);
      }
      st.append(stb);db.append(st);d.append(db);
      d.onclick=e=>{if(e.target===d)d.close()};d.onclose=()=>d.remove();
      document.body.append(d);d.showModal();
     },'icon-btn'));
    }
    tdAct.append(aw);
    tr.append(el('td',g.name||g.title_id),el('td',g.title_id),el('td',g.version||'—'),el('td',g.size?formatSize(g.size):'—'),tdSave,tdLast,tdAct);
    tb.append(tr);
   }
   tbl.append(tb);card.append(tbl);
  }
  content.append(card);
 }
}
function mappingEditor(parent,c,opts={}){
 const bar=el('div',undefined,'storage-action-bar');
 const left=el('div',undefined,'row');
 const right=el('div',undefined,'row');
 const wrap=el('div');
 const rows=[];
 function add(m={id:'folder-'+Math.random().toString(36).slice(2,9),path:c.data_dir==='/data'?'/packages':'',category:'games',enabled:true}){
 const box=el('div',undefined,'mapping'),path=field(box,'Package folder',m.path,'text',c.data_dir==='/data'?'Use /packages for the mounted games folder. Other host folders need a Compose mount.':'Choose a folder on the computer running the server. Subfolders are included.');path.placeholder=c.data_dir==='/data'?'/packages':'C:\\PS4Packages or /srv/ps4';
 const controls=el('div',undefined,'row');controls.append(button('Browse folders',()=>browse(path)),button('Remove',()=>{box.remove();rows.splice(rows.indexOf(row),1)}));box.append(controls);
 const grid=el('div',undefined,'form-grid'),cat=field(grid,'Feed category',m.category,'text','Use games, updates, dlc, or your own short name.'),enabled=field(grid,'Include this folder',m.enabled,'checkbox');box.append(grid);
 const advanced=el('details');advanced.append(el('summary','Folder identifier'));const id=field(advanced,'Stable mapping ID',m.id,'text','Generated automatically. Keep it unchanged to reuse cached scans.');box.append(advanced);
 const row={box,id,path,cat,enabled};rows.push(row);wrap.prepend(box);
 }
 const addBtn=button('+ Add Folder',()=>add(),'primary');
 left.append(addBtn);
 if(opts.onSave){
  left.append(button('Save Folders',async()=>{
   await opts.onSave(rows.map(r=>({id:r.id.value.trim(),path:r.path.value.trim(),category:r.cat.value.trim(),enabled:r.enabled.checked})));
  },'primary'));
 }
 if(opts.extraButtons){for(const b of opts.extraButtons)right.append(b);}
 bar.append(left,right);
 parent.append(bar,wrap);
 for(const m of c.mappings||[])add(m);
 // Keep initial order matching saved mappings (add prepends so reverse when loading)
 const children=[...wrap.children].reverse();wrap.replaceChildren(...children);
 return()=>rows.map(r=>({id:r.id.value.trim(),path:r.path.value.trim(),category:r.cat.value.trim(),enabled:r.enabled.checked}));
}
async function browse(input){
 const d=el('dialog'),body=el('div',undefined,'browser'),path=el('input'),error=el('p',undefined,'error');path.value=input.value||'';path.setAttribute('aria-label','Directory path');
 const select=button('Use this folder',()=>{input.value=path.value;d.close();d.remove()},'primary');select.disabled=true;
 const controls=el('div',undefined,'actions');controls.append(button('Cancel',()=>{d.close();d.remove()}),select);
 d.append(el('h2','Choose a server folder'),el('p','These folders belong to the server. In Docker, /packages is the mounted games folder. Host folders must be added to Compose first.','muted'),path,button('Open path',()=>load(path.value)),error,body,controls);document.body.append(d);d.showModal();
 async function load(p){select.disabled=true;error.textContent='';const loading=el('progress');loading.setAttribute('aria-label','Loading folders');body.replaceChildren(loading,el('p','Reading folders from the server…','muted'));try{const b=await api('directories?path='+encodeURIComponent(p));path.value=b.path;body.replaceChildren(button('↑ Parent folder',()=>load(b.parent)));for(const root of b.roots||[])body.append(button(root,()=>load(root)));for(const dir of b.directories)body.append(button(dir.split(/[\\/]/).filter(Boolean).pop()||dir,()=>load(dir)));if(!b.directories.length)body.append(el('p','No subfolders. You can select this folder.','muted'));select.disabled=false}catch(e){body.replaceChildren();error.textContent=e.message}}
 await load(input.value||'');
}
function generalFields(parent,c){
 const pub=field(parent,'Public URL for your PS4',c.public_url,'url','The address your PS4 uses to reach this server, for example http://192.168.1.20:8080. Include the published Docker port.');pub.placeholder='http://192.168.1.20:8080';
 const data=field(parent,'Application data folder',c.data_dir,'text','Stores covers and catalogs. Keep /data in Docker; package files stay in your package folder.');
 const advanced=el('details');advanced.append(el('summary','Advanced network and appearance settings'));
 const grid=el('div',undefined,'form-grid'),listen=field(grid,'Web listener',c.listen,'text','In Docker, match the internal port to PS4_LISTEN. The published host port belongs in Public URL.'),dl=field(grid,'Separate download listener',c.download_listen,'text','Optional. Leave blank to use the web listener.');advanced.append(grid);
 const du=field(advanced,'Download public URL',c.download_url,'url','Only needed for a separate download listener.'),bg=field(advanced,'Background image path',c.background);parent.append(advanced);
 return()=>({listen:listen.value,public_url:pub.value.trim().replace(/\/$/,''),data_dir:data.value.trim(),download_listen:dl.value,download_url:du.value.trim().replace(/\/$/,''),background:bg.value});
}
function credentials(parent,c,required=false){
 const u=field(parent,'Administrator username',c.admin.username||'admin'),p=field(parent,required?'Password':'New password',required?(c.admin.password||''):'','password',required?'At least 12 characters. You will use this to sign in to Administration.':'Leave blank to keep your current password.');u.autocomplete='username';p.autocomplete='new-password';
 return()=>{if(required){if(!u.value.trim())invalid(u,'Enter an administrator username.');if(p.value.length<12)invalid(p,'Use at least 12 characters for your password.')}return {username:u.value.trim(),password:p.value}};
}
function scanFields(parent,c){
 const start=field(parent,'Scan when the server starts',c.scan.startup,'checkbox','Recommended. Finds new packages after a restart.'),interval=field(parent,'Check for new packages every',c.scan.interval_minutes,'number','Minutes. Use 15 for automatic checks, or 0 to scan manually.');interval.min='0';interval.step='1';
 const ignoreRus=field(parent,'Ignore [RUS]-only packages during scanning',Boolean(c.scan.ignore_rus_only),'checkbox','When enabled, both internal NAS and Cloud Storage scans skip Russian-only bracketed filenames such as Game_[Rus].pkg or Game_[RUS].pkg (useful when keeping them solely for torrent seeding). Multi-language releases like [Eng], [MULTI], and [MULTI+RUS] remain indexed and are marked with an "RU variant" badge when a matching [RUS] file exists.');
 return()=>({startup:start.checked,interval_minutes:Number(interval.value),ignore_rus_only:ignoreRus.checked});
}
function igdbFields(parent,c){
 parent.append(el('p','IGDB adds descriptions, genres and screenshots. It is optional: your packages and downloads work without it.','muted'));
 const enabled=field(parent,'Fetch game details from IGDB',c.igdb.enabled,'checkbox');
 const inputs=el('div'),id=field(inputs,'IGDB Client ID',c.igdb.client_id),secret=field(inputs,'IGDB Client Secret','','password','Leave blank to keep the saved secret.');parent.append(inputs);
 const link=el('a','How to get IGDB credentials');link.href='https://api-docs.igdb.com/#account-creation';link.target='_blank';link.rel='noopener noreferrer';inputs.append(link);
 const toggle=()=>{inputs.hidden=!enabled.checked};enabled.addEventListener('change',toggle);toggle();
 return()=>{if(enabled.checked&&!id.value.trim())invalid(id,'Enter your IGDB Client ID, or turn off game details for now.');if(enabled.checked&&!secret.value&&!c.igdb.client_secret&&!savedIGDBSecret)invalid(secret,'Enter your IGDB Client Secret, or skip game details for now.');return {...c.igdb,enabled:enabled.checked,client_id:id.value.trim(),client_secret:secret.value||c.igdb.client_secret||''}};
}
async function setup(){
 heading.textContent='Server setup';let c;
 const token=new URLSearchParams(location.hash.slice(1)).get('token');
 if(token){const b=await api('setup/open','POST',{token});csrf=b.csrf;c=b.config;savedIGDBSecret=Boolean(b.igdb_secret_set);history.replaceState(null,'','/setup')}
 else{const b=await api('auth/session');if(!b.setup)throw Error('Open the full setup link from your server terminal or container logs, including #token=.');csrf=b.csrf;c=b.config;savedIGDBSecret=Boolean(b.igdb_secret_set)}
 if(!c.public_url&&!['localhost','127.0.0.1','[::1]'].includes(location.hostname))c.public_url=location.origin;
 let step=0;const shell=el('div',undefined,'wizard'),stepsList=el('ol',undefined,'wizard-steps'),panel=el('div',undefined,'panel wizard-panel');shell.append(stepsList,panel);content.append(shell);const save={};
 const steps=[
 ['Account','Create your administrator account','Protect settings with a username and password. Your PS4 downloads will not need a login.',()=>{save.admin=credentials(panel,c,true)}],
 ['Folders','Choose your package folders','Add a folder containing PS4 .pkg files. Subfolders are scanned automatically.',()=>{if(!c.mappings.length)panel.append(el('p',c.data_dir==='/data'?'In this container, start with /packages. This is the games folder mounted by Compose.':'Choose folders on the computer running this server.','muted'));save.mappings=mappingEditor(panel,c)}],
 ['Connection','Make the server reachable','Use the address your PS4 can open on your home network.',()=>{save.general=generalFields(panel,c)}],
 ['Scanning','Keep your library current','Scans read package details without copying large game files.',()=>{save.scan=scanFields(panel,c)}],
 ['Game details','Add optional game details','You can skip this and enable it later in Administration.',()=>{save.igdb=igdbFields(panel,c)}],
 ['Review','Ready to build your library','Save your settings, then sign in to start scanning. Packages appear before optional game details finish.',()=>{
 const review=el('dl',undefined,'review');for(const [label,value]of [['Public URL',c.public_url],['Package folders',c.mappings.filter(m=>m.enabled).map(m=>m.path).join(', ')||'None yet — add a folder later'],['Data folder',c.data_dir],['Game details',c.igdb.enabled?'Enabled (runs after packages appear)':'Skipped']])review.append(el('dt',label),el('dd',value));panel.append(review);
 }]
 ];
 function draw(){message.textContent='';stepsList.replaceChildren();steps.forEach((entry,index)=>{const li=el('li',entry[0],index===step?'active':index<step?'done':'');if(index===step)li.setAttribute('aria-current','step');stepsList.append(li)});panel.replaceChildren(el('p',`Step ${step+1} of ${steps.length}`,'step-counter'),el('h2',steps[step][1]),el('p',steps[step][2],'step-description'));steps[step][3]();const actions=el('div',undefined,'actions');if(step>0)actions.append(button('Back',()=>{collect(false);step--;draw()}));
 if(step<steps.length-1)actions.append(button('Continue',async()=>{collect(true);if(step===1)for(const m of c.mappings.filter(m=>m.enabled)){try{await api('directories?path='+encodeURIComponent(m.path))}catch(e){throw Error(`Cannot use ${m.path}: ${e.message}`)}}step++;draw()},'primary'));
 else actions.append(button('Save and start',async()=>{const result=await api('setup','PUT',c);location.href='/login?first=1'+(result.restart_required?'&restart=1':'')},'primary'));panel.append(actions);
 }
 function collect(validate){
 if(step===0){if(validate)c.admin=save.admin();else{const inputs=panel.querySelectorAll('input');c.admin={username:inputs[0].value,password:inputs[1].value}}}
 if(step===1){c.mappings=save.mappings();if(validate){const ids=new Set();for(const m of c.mappings){if(!/^[a-zA-Z0-9][a-zA-Z0-9_-]{0,79}$/.test(m.id)||!/^[a-zA-Z0-9][a-zA-Z0-9_-]{0,79}$/.test(m.category)||ids.has(m.id))throw Error('Use distinct folder identifiers and simple feed names: letters, numbers, underscores or hyphens.');ids.add(m.id);if(m.enabled&&!m.path)throw Error('Select a package folder, or remove the empty folder row.')}}}
 if(step===2){Object.assign(c,save.general());if(validate){let u;try{u=new URL(c.public_url)}catch{throw Error('Enter a full public URL, for example http://192.168.1.20:8080.')}if(!['http:','https:'].includes(u.protocol)||u.username||u.password||u.search||u.hash||u.pathname!=='/'||['0.0.0.0','[::]','*'].includes(u.hostname))throw Error('Enter the HTTP or HTTPS address of your server, with its port and without a path.');if(!c.data_dir)throw Error('Enter a writable application data folder. In Docker, keep /data.')}}
 if(step===3){c.scan=save.scan();if(validate&&(!Number.isSafeInteger(c.scan.interval_minutes)||c.scan.interval_minutes<0))throw Error('Enter a whole number of minutes: 15 for automatic checks, or 0 for manual scanning.')}
 if(step===4){if(validate)c.igdb=save.igdb();else{const fields=panel.querySelectorAll('input');c.igdb={...c.igdb,enabled:fields[0].checked,client_id:fields[1].value,client_secret:fields[2].value||c.igdb.client_secret||''}}}
 }draw();
}
function uiSettingsFields(parent){
 const cur={
  theme:localStorage.getItem('ps4_ui_theme')||'ps4-blue',
  view:localStorage.getItem('ps4_view_mode')||'posters',
  density:localStorage.getItem('ps4_ui_density')||'normal',
  dates:localStorage.getItem('ps4_ui_dates')||'relative',
  toastPos:getToastPosition(),
  toastDur:getToastDuration()
 };
 const grid=el('div',undefined,'form-grid');
 const sel=(lbl,opts,val)=>{const l=el('label',lbl),s=el('select');for(const [v,t]of opts){const o=el('option',t);o.value=v;s.append(o)}s.value=val;l.append(s);grid.append(l);return s};
 const langSel=sel(t('settings.language','UI Language'),[['en','English'],['ro','Română']],localStorage.getItem('ps4_ui_lang')||'en');
 const theme=sel('Theme',[['ps4-blue','PS4 Blue (Default)'],['oled','Midnight OLED']],cur.theme);
 const view=sel('Default Library View',[['posters','Posters'],['table','Table'],['overview','Overview']],cur.view);
 const density=sel('Poster Grid Density',[['compact','Compact'],['normal','Normal'],['large','Large']],cur.density);
 const dates=sel('Date Format',[['relative','Relative (e.g. 2 days ago)'],['iso','YYYY-MM-DD'],['eu','DD/MM/YYYY']],cur.dates);
 const toastPos=sel(t('settings.toast_position','Notification Position'),[
  ['top-right',t('toast.pos_top_right','Top Right (Default)')],
  ['top-left',t('toast.pos_top_left','Top Left')],
  ['bottom-right',t('toast.pos_bottom_right','Bottom Right')],
  ['bottom-left',t('toast.pos_bottom_left','Bottom Left')]
 ],cur.toastPos);
 const durLabel=el('label',t('settings.toast_duration','Notification Duration (seconds)'));
 const durRow=el('div',undefined,'range-row');
 const durRange=el('input');durRange.type='range';durRange.min='1';durRange.max='20';durRange.step='1';durRange.value=String(cur.toastDur);
 const durVal=el('span',cur.toastDur+' s','range-value');
 durRange.addEventListener('input',()=>{durVal.textContent=durRange.value+' s'});
 durRow.append(durRange,durVal);durLabel.append(durRow);grid.append(durLabel);
 parent.append(grid);
 const testRow=el('div',undefined,'row');testRow.style.marginTop='10px';
 testRow.append(button(t('settings.toast_test','Test Notification'),()=>{
  const prevPos=localStorage.getItem('ps4_toast_position');
  const prevDur=localStorage.getItem('ps4_toast_duration');
  localStorage.setItem('ps4_toast_position',toastPos.value);
  localStorage.setItem('ps4_toast_duration',durRange.value);
  ensureToastContainer();
  notify(t('toast.test_message','Playarr notification preview (hover to pause, click to copy).'));
  if(prevPos===null)localStorage.removeItem('ps4_toast_position');else localStorage.setItem('ps4_toast_position',prevPos);
  if(prevDur===null)localStorage.removeItem('ps4_toast_duration');else localStorage.setItem('ps4_toast_duration',prevDur);
 }));
 parent.append(testRow);
 return()=>{
  localStorage.setItem('ps4_ui_lang',langSel.value);uiLang=langSel.value;
  localStorage.setItem('ps4_ui_theme',theme.value);
  localStorage.setItem('ps4_view_mode',view.value);
  localStorage.setItem('ps4_ui_density',density.value);
  localStorage.setItem('ps4_ui_dates',dates.value);
  localStorage.setItem('ps4_toast_position',toastPos.value);
  localStorage.setItem('ps4_toast_duration',String(Math.min(20,Math.max(1,Math.round(Number(durRange.value)||6)))));
  ensureToastContainer();
 };
}
function securityFields(parent,c){
 const u=field(parent,'Username',c.admin.username||'admin');u.autocomplete='username';
 const em=field(parent,'Administrator email',c.admin.email||'','email','Receives all admin notifications (new users, paired consoles, save backups, errors, digests).');em.autocomplete='email';
 const grid=el('div',undefined,'form-grid');
 const p=field(grid,'New Password','','password','Leave blank to keep your current password.');p.autocomplete='new-password';
 const p2=field(grid,'Password Confirmation','','password','Re-enter new password to confirm.');p2.autocomplete='new-password';
 parent.append(grid);
 return()=>{
  if(!u.value.trim())invalid(u,'Enter an administrator username.');
  if(em.value.trim()&&(!em.value.trim().includes('@')||/[\s,;]/.test(em.value.trim())))invalid(em,'Enter a valid single administrator email address.');
  if(p.value&&p.value!==p2.value)invalid(p2,'Passwords do not match.');
  return {username:u.value.trim(),email:em.value.trim(),password:p.value};
 };
}
async function admin(){
 const rawTab=new URLSearchParams(location.search).get('tab')||'status';
 const isStorageRoute=(rawTab==='storage'||rawTab==='folders'||rawTab==='cloud');
 const tab=isStorageRoute?'storage':rawTab;
 setActiveNav(tab);
 const titles={storage:'Storage',scanning:'Scanning Settings',metadata:'Metadata & IGDB',general:'General & UI Settings',status:'System Status',tasks:'Tasks',audit:'Library Audit & PKG Health',clients:'Connected Consoles & IPs',analytics:'Analytics & World Map',downloads:'Global Download History',logs:'System Logs',users:'Users & Administrators'};
 heading.textContent=titles[tab]||'Settings';
 let refreshing=false;const session=await api('auth/session');csrf=session.csrf;savedIGDBSecret=Boolean(session.igdb_secret_set);applyRoleChrome(session);document.querySelector('#logout').hidden=false;
 if(session.user&&session.user.role&&session.user.role!=='admin'){
  content.append(el('div','Administrator access is required for this section.','panel error'));
  return;
 }

 if(tab==='storage'){
  const qs=new URLSearchParams(location.search);
  let activeSub=qs.get('sub')||(rawTab==='cloud'?'cloud':'internal');
  if(activeSub!=='internal'&&activeSub!=='cloud')activeSub='internal';

  const [srvCfg,cloudInit]=await Promise.all([api('settings'),api('cloud')]);
  let cloudCfg=cloudInit;
  let activeMode=cloudCfg.storage_mode||'both';
  const modeMeta={
   both:{title:'Both Storages',desc:'Internal NAS folders + all enabled Cloud sources.'},
   internal:{title:'Internal Storage Only',desc:'Only local NAS package folders are scanned & served.'},
   cloud:{title:'Cloud Storage Only',desc:'Only enabled Cloud sources are scanned & served.'}
  };
  const modeLabels={both:'Both (Internal + Cloud)',internal:'Internal Storage Only',cloud:'Cloud Storage Only'};

  // Draft cloud sources array (supports unlimited providers).
  let sources=(Array.isArray(cloudCfg.sources)?cloudCfg.sources:[]).map(s=>({...s,_pw:'',_tok:'',_ak:''}));
  if(!sources.length&&cloudCfg.base_url){
   sources=[{
    id:'feral-1',name:'Feral Hosting',provider:cloudCfg.provider||'feral',enabled:Boolean(cloudCfg.enabled),
    base_url:cloudCfg.base_url,index_url:cloudCfg.index_url||'',category:cloudCfg.category||'games',
    username:cloudCfg.username||'',password_set:Boolean(cloudCfg.password_set),token_set:Boolean(cloudCfg.token_set),
    api_key_set:false,proxy_downloads:Boolean(cloudCfg.proxy_downloads),_pw:'',_tok:'',_ak:''
   }];
  }

  const modePanel=el('div',undefined,'panel');
  modePanel.append(el('h2','Storage Source Mode'));
  modePanel.append(el('p','Controls which storage(s) feed your Playarr library, PS4 feeds, Library Scan, Artwork Caching, and HLS Video tasks.','muted'));
  const modeGrid=el('div',undefined,'storage-mode-grid');
  const modeBtns={};
  const renderModeButtons=()=>{
   for(const [k,b] of Object.entries(modeBtns))b.classList.toggle('active',k===activeMode);
  };
  const saveCloudPayload=async(newMode)=>{
   const m=newMode||activeMode;
   const payload={
    storage_mode:m,
    sources:sources.map((s,i)=>({
     id:(s.id||'').trim()||`cloud-${i+1}`,
     name:(s.name||'').trim()||(s.provider==='torbox'?'TorBox':'Feral Hosting'),
     provider:s.provider||'feral',
     enabled:Boolean(s.enabled),
     base_url:(s.base_url||'').trim(),
     index_url:(s.index_url||'').trim(),
     category:(s.category||'games').trim()||'games',
     username:(s.username||'').trim(),
     password:s._pw||'',
     token:s._tok||'',
     api_key:s._ak||'',
     proxy_downloads:Boolean(s.proxy_downloads)
    }))
   };
   const saved=await api('cloud','PUT',payload);
   cloudCfg=saved;
   activeMode=saved.storage_mode||m;
   sources=(saved.sources||[]).map(s=>({...s,_pw:'',_tok:'',_ak:''}));
   renderModeButtons();
   renderSubTabs();
   renderKPI(saved);
   renderFiles(saved);
   renderSources();
   return saved;
  };
  for(const k of ['both','internal','cloud']){
   const b=document.createElement('button');
   b.type='button';
   b.className='storage-mode-card'+(activeMode===k?' active':'');
   b.append(el('strong',modeMeta[k].title),el('span',modeMeta[k].desc));
   b.onclick=async()=>{
    if(activeMode===k)return;
    const prev=activeMode;
    activeMode=k;
    renderModeButtons();
    try{
     await saveCloudPayload(k);
     notify(`Storage mode set to: ${modeLabels[k]}. All tasks now follow this mode.`);
    }catch(e){
     activeMode=prev;
     renderModeButtons();
     notify(e.message,true);
    }
   };
   modeBtns[k]=b;
   modeGrid.append(b);
  }
  modePanel.append(modeGrid);

  const tabBar=el('div',undefined,'storage-subtabs');
  const internalPane=el('div');
  const cloudPane=el('div');
  const renderSubTabs=()=>{
   tabBar.replaceChildren();
   const intCount=(srvCfg.mappings||[]).length;
   const cldActive=sources.filter(s=>s.enabled).length;
   const mk=(key,label,count)=>{
    const btn=document.createElement('button');
    btn.type='button';
    btn.className='storage-subtab'+(activeSub===key?' active':'');
    btn.append(document.createTextNode(label));
    const pill=el('span',String(count),'pill-count');
    btn.append(pill);
    btn.onclick=()=>{
     activeSub=key;
     internalPane.hidden=(activeSub!=='internal');
     cloudPane.hidden=(activeSub!=='cloud');
     const u=new URL(location.href);
     u.searchParams.set('tab','storage');
     u.searchParams.set('sub',key);
     history.replaceState(null,'',u.toString());
     renderSubTabs();
    };
    return btn;
   };
   tabBar.append(mk('internal','Internal Storage',intCount),mk('cloud','Cloud Storage',cldActive));
  };

  // --- INTERNAL STORAGE PANE ---
  const intPanel=el('div',undefined,'panel');
  intPanel.append(el('h2','Internal Storage Folders'));
  intPanel.append(el('p','Local or Docker-mounted folders containing .pkg files. Subfolders are scanned recursively.','muted'));
  mappingEditor(intPanel,srvCfg,{
   onSave:async(mappings)=>{
    const b=await api('settings','PUT',{...srvCfg,mappings});
    srvCfg.mappings=mappings;
    renderSubTabs();
    notify(b.restart_required?'Folders saved. Restart required for network/data changes.':'Internal folders saved.');
   },
   extraButtons:[
    button('▶ Scan Library',async()=>{
     await api('scan','POST',{force:false});
     notify('Library scan started (respecting Storage Source Mode).');
    })
   ]
  });
  internalPane.append(intPanel);

  // --- CLOUD STORAGE PANE ---
  const kpi=el('div',undefined,'stats');kpi.style.marginBottom='14px';
  const filesWrap=el('div');filesWrap.style.marginTop='16px';
  const sourcesList=el('div');
  const cloudStatus=el('p',cloudCfg.last_error?'Last error: '+cloudCfg.last_error:(cloudCfg.scanned_at?'Last scan: '+new Date(cloudCfg.scanned_at).toLocaleString():'Not scanned yet.'),cloudCfg.last_error?'error':'muted');
  cloudStatus.style.margin='6px 0 0';

  const renderFiles=d=>{
   filesWrap.replaceChildren();
   const list=d.files||[];
   if(!list.length)return;
   const fp=el('div',undefined,'panel');
   fp.append(el('h2',`Indexed Cloud Files (${list.length})`));
   const tbl=el('table',undefined,'sonarr-table');
   tbl.innerHTML='<thead><tr><th>Source</th><th>Status</th><th>Game / File</th><th>Title ID</th><th>Type / Version</th><th>Size</th></tr></thead>';
   const tb=el('tbody');
   for(const f of list){
    const tr=el('tr');
    const tdSrc=el('td');
    tdSrc.append(el('span',f.source_name||f.source_id||'Cloud','chip'));
    const tdSt=el('td');
    const badge=el('span',f.downloading?'Downloading':'Ready','chip');
    if(f.downloading){badge.style.background='rgba(245,158,11,0.18)';badge.style.color='#fbbf24';badge.style.borderColor='rgba(251,191,36,0.45)'}
    else{badge.style.background='rgba(16,185,129,0.18)';badge.style.color='#34d399';badge.style.borderColor='rgba(52,211,153,0.45)'}
    tdSt.append(badge);
    const tdN=el('td');
    const nameRow=el('div');nameRow.style.display='flex';nameRow.style.alignItems='center';nameRow.style.gap='6px';nameRow.style.flexWrap='wrap';
    nameRow.append(el('strong',f.name||f.rel_path));
    if(f.has_rus_variant){
     const rv=el('span','RU variant','chip');
     rv.title='A matching [RUS] file was ignored on this source';
     rv.style.fontSize='10.5px';rv.style.background='rgba(245,158,11,0.16)';rv.style.color='#fcd34d';
     nameRow.append(rv);
    }
    tdN.append(nameRow,el('div',f.rel_path,'pkg-path'));
    tr.append(tdSrc,tdSt,tdN,el('td',f.title_id||'—'),el('td',`${f.type||'game'} · v${f.version||'—'}`),el('td',f.size_bytes?formatSize(f.size_bytes):'—'));
    tb.append(tr);
   }
   tbl.append(tb);fp.append(tbl);filesWrap.append(fp);
  };
  const renderKPI=d=>{
   kpi.replaceChildren();
   for(const [v,l] of [
    [modeLabels[d.storage_mode||activeMode]||'Both','active storage mode'],
    [sources.filter(s=>s.enabled).length,'active cloud sources'],
    [d.file_count||0,'ready cloud PKGs'],
    [d.downloading_count||0,'downloading (.pkg.part)'],
    [formatSize(d.total_bytes||0),'cloud library size']
   ]){
    const st=el('div',undefined,'stat');st.append(el('strong',String(v)),el('span',l));kpi.append(st);
   }
  };

  const renderSources=()=>{
   sourcesList.replaceChildren();
   if(!sources.length){
    const empty=el('div',undefined,'panel');
    empty.append(el('p','No cloud storage sources yet. Click "+ Add Cloud Source" above to add TorBox or Feral Hosting / Remote HTTP.','muted'));
    sourcesList.append(empty);
    return;
   }
   sources.forEach((src,idx)=>{
    const isTorbox=src.provider==='torbox';
    const card=el('div',undefined,'cloud-source-card'+(isTorbox?' torbox':'')+(!src.enabled?' disabled':''));

    const head=el('div',undefined,'cloud-source-head');
    const titleWrap=el('div',undefined,'cloud-source-title');

    const enWrap=document.createElement('label');
    enWrap.style.display='inline-flex';enWrap.style.alignItems='center';enWrap.style.gap='6px';enWrap.style.margin='0';enWrap.style.cursor='pointer';
    const enChk=document.createElement('input');enChk.type='checkbox';enChk.checked=Boolean(src.enabled);
    enChk.onchange=()=>{src.enabled=enChk.checked;card.classList.toggle('disabled',!src.enabled);renderSubTabs();};
    enWrap.append(enChk,el('span','Enabled'));

    const nameIn=document.createElement('input');nameIn.type='text';nameIn.value=src.name||'';nameIn.placeholder='Source name';
    nameIn.oninput=()=>{src.name=nameIn.value;};

    const provSel=document.createElement('select');
    for(const [v,l] of [
     ['feral','Feral Hosting / Remote HTTP'],
     ['torbox','TorBox API']
    ]){
     const o=el('option',l);o.value=v;if((src.provider||'feral')===v)o.selected=true;provSel.append(o);
    }
    provSel.onchange=()=>{
     src.provider=provSel.value;
     if(src.provider==='torbox'&&(!src.name||src.name==='Feral Hosting'))src.name='TorBox';
     if(src.provider==='feral'&&src.name==='TorBox')src.name='Feral Hosting';
     renderSources();
    };

    const stChip=el('span',src.enabled?'Active':'Disabled','chip');
    if(src.enabled){stChip.style.background=isTorbox?'rgba(168,85,247,0.22)':'rgba(16,185,129,0.18)';stChip.style.color=isTorbox?'#d8b4fe':'#34d399';stChip.style.borderColor=isTorbox?'rgba(168,85,247,0.45)':'rgba(52,211,153,0.45)';}

    titleWrap.append(enWrap,nameIn,provSel,stChip);

    const rmBtn=button('Remove',()=>{
     if(!confirm(`Remove cloud source "${src.name||src.id}"?`))return;
     sources.splice(idx,1);
     renderSources();
     renderSubTabs();
    },'icon-btn');
    rmBtn.style.color='#f87171';
    head.append(titleWrap,rmBtn);
    card.append(head);

    if(isTorbox){
     card.append(el('p','Connect your TorBox account using your API key (torbox.app → Settings → API). Playarr indexes cached/completed .pkg files via mylist and streams PS4 downloads straight from TorBox CDN via HTTP 302 (your API key is never exposed to the PS4).','muted'));
     const grid=el('div',undefined,'form-grid');
     const akIn=field(grid,'TorBox API Key',src._ak||'','password',src.api_key_set?'Saved on server. Leave blank to keep existing.':'Paste your API key from torbox.app.');
     akIn.oninput=()=>{src._ak=akIn.value;};
     const catIn=field(grid,'Feed category',src.category||'games','text','Usually "games".');
     catIn.oninput=()=>{src.category=catIn.value.trim();};
     card.append(grid);

     const adv=el('details');adv.style.marginTop='8px';
     adv.append(el('summary','Advanced'));
     const agrid=el('div',undefined,'form-grid');
     const baseIn=field(agrid,'API Base URL override (optional)',src.base_url||'','url','Leave blank to use https://api.torbox.app');
     baseIn.oninput=()=>{src.base_url=baseIn.value.trim();};
     const idIn=field(agrid,'Stable Source ID',src.id||'','text','Used in /cloud/pkg/<source_id>/... URLs.');
     idIn.oninput=()=>{src.id=idIn.value.trim();};
     adv.append(agrid);
     const prxChk=field(adv,'Proxy downloads through NAS (off = direct HTTP 302 to TorBox CDN — recommended)',Boolean(src.proxy_downloads),'checkbox');
     prxChk.onchange=()=>{src.proxy_downloads=prxChk.checked;};
     card.append(adv);

     const msg=el('p','','muted');msg.style.margin='8px 0 0';
     const acts=el('div',undefined,'row');acts.style.gap='8px';acts.style.marginTop='10px';
     acts.append(
      button('Test Connection',async()=>{
       msg.className='muted';msg.textContent='Testing TorBox API connection…';
       try{
        const res=await api('cloud/test','POST',{
         source_id:src.id||'',provider:'torbox',api_key:akIn.value,base_url:baseIn.value.trim()
        });
        const dlPart=res.downloading_count?` and ${res.downloading_count} downloading`:'';
        msg.className='success';msg.textContent=`Success! Found ${res.file_count} ready PKG(s)${dlPart} (${formatSize(res.total_bytes||0)}).`;
        notify(`${src.name||'TorBox'}: ${res.file_count} ready${dlPart}.`);
       }catch(e){msg.className='error';msg.textContent=e.message;notify(e.message,true);}
      })
     );
     card.append(acts,msg);
    }else{
     const grid=el('div',undefined,'form-grid');
     const baseIn=field(grid,'Base URL (Nginx autoindex or HTTP folder)',src.base_url||'','url','Example: https://server.feralhosting.com/username/games/');
     baseIn.oninput=()=>{src.base_url=baseIn.value.trim();};
     const catIn=field(grid,'Feed category',src.category||'games','text','Usually "games".');
     catIn.oninput=()=>{src.category=catIn.value.trim();};
     card.append(grid);

     const adv=el('details');adv.style.marginTop='8px';
     adv.append(el('summary','Authentication & Advanced'));
     const idxIn=field(adv,'Optional JSON Index URL (leave blank for Nginx autoindex)',src.index_url||'','url');
     idxIn.oninput=()=>{src.index_url=idxIn.value.trim();};
     const agrid=el('div',undefined,'form-grid');
     const uIn=field(agrid,'Basic Auth Username (optional)',src.username||'','text');
     uIn.oninput=()=>{src.username=uIn.value.trim();};
     const pIn=field(agrid,'Basic Auth Password (optional)',src._pw||'','password',src.password_set?'Saved on server. Leave blank to keep existing.':'');
     pIn.oninput=()=>{src._pw=pIn.value;};
     const tIn=field(agrid,'Secret ?token= parameter (optional)',src._tok||'','password',src.token_set?'Saved on server. Leave blank to keep existing.':'Appended to download redirects if your Nginx validates a token.');
     tIn.oninput=()=>{src._tok=tIn.value;};
     const idIn=field(agrid,'Stable Source ID',src.id||'','text','Used in /cloud/pkg/<source_id>/... URLs.');
     idIn.oninput=()=>{src.id=idIn.value.trim();};
     adv.append(agrid);
     const prxChk=field(adv,'Proxy downloads through NAS (off = direct HTTP 302 — recommended)',Boolean(src.proxy_downloads),'checkbox');
     prxChk.onchange=()=>{src.proxy_downloads=prxChk.checked;};
     card.append(adv);

     const msg=el('p','','muted');msg.style.margin='8px 0 0';
     const acts=el('div',undefined,'row');acts.style.gap='8px';acts.style.marginTop='10px';
     acts.append(
      button('Test Connection',async()=>{
       msg.className='muted';msg.textContent='Testing connection…';
       try{
        const res=await api('cloud/test','POST',{
         source_id:src.id||'',base_url:baseIn.value.trim(),index_url:idxIn.value.trim(),
         username:uIn.value.trim(),password:pIn.value,token:tIn.value
        });
        const dlPart=res.downloading_count?` and ${res.downloading_count} downloading (.pkg.part)`:'';
        msg.className='success';msg.textContent=`Success! Found ${res.file_count} ready PKG(s)${dlPart} (${formatSize(res.total_bytes||0)}).`;
        notify(`${src.name||'Source'}: ${res.file_count} ready${dlPart}.`);
       }catch(e){msg.className='error';msg.textContent=e.message;notify(e.message,true);}
      })
     );
     card.append(acts,msg);
    }
    sourcesList.append(card);
   });
  };

  const cloudTop=el('div',undefined,'storage-action-bar');
  const cloudTopLeft=el('div',undefined,'row');
  const cloudTopRight=el('div',undefined,'row');
  cloudTopLeft.append(
   button('+ Add Cloud Source',()=>{
    const n=sources.length+1;
    sources.unshift({
     id:`cloud-${Date.now().toString(36).slice(-5)}-${n}`,
     name:`Cloud Source ${n}`,provider:'feral',enabled:true,
     base_url:'',index_url:'',category:'games',username:'',
     password_set:false,token_set:false,api_key_set:false,proxy_downloads:false,
     _pw:'',_tok:'',_ak:''
    });
    renderSources();
    renderSubTabs();
   },'primary'),
   button('Save Cloud Sources',async()=>{
    try{
     await saveCloudPayload();
     notify('Cloud sources saved.');
    }catch(e){notify(e.message,true);}
   },'primary')
  );
  cloudTopRight.append(
   button('Scan All Cloud Sources',async()=>{
    cloudStatus.className='muted';cloudStatus.textContent='Scanning all enabled cloud sources…';
    try{
     await saveCloudPayload();
     const res=await api('cloud/scan','POST',{});
     cloudCfg=res;renderKPI(res);renderFiles(res);
     const dlPart=res.downloading_count?` + ${res.downloading_count} downloading (.pkg.part)`:'';
     cloudStatus.className='success';
     cloudStatus.textContent=`Indexed ${res.file_count} ready PKG(s)${dlPart} (${formatSize(res.total_bytes||0)}) at ${new Date(res.scanned_at).toLocaleString()}.`;
     notify(`Indexed ${res.file_count} ready${dlPart}!`);
    }catch(e){cloudStatus.className='error';cloudStatus.textContent=e.message;notify(e.message,true);}
   })
  );
  cloudTop.append(cloudTopLeft,cloudTopRight);

  const cloudWrapPanel=el('div',undefined,'panel');
  cloudWrapPanel.append(el('h2','Cloud Storage Providers'));
  cloudWrapPanel.append(el('p','Connect one or more Feral Hosting / Nginx HTTP servers and TorBox API accounts. PS4 downloads go straight from the cloud provider via HTTP 302 (0 MB NAS traffic).','muted'));
  cloudWrapPanel.append(cloudTop,sourcesList,cloudStatus);

  const guide=el('div',undefined,'panel');guide.style.marginTop='16px';
  const det=el('details');det.open=!sources.some(s=>s.base_url);
  det.append(el('summary','Quick Feral Hosting SSH setup (2 commands — copy & paste)'));
  det.append(el('pre',`# 1. Link your ruTorrent downloads folder into Nginx public_html:\nln -s ~/private/rtorrent/data ~/www/$(whoami)/public_html/games\n\n# 2. Enable directory listing ONLY for this folder (so Playarr can scan .pkg files):\nmkdir -p ~/.nginx/conf.d/000-default-server.d\nprintf 'location /games/ { autoindex on; }\\n' > ~/.nginx/conf.d/000-default-server.d/playarr.conf\n/usr/sbin/nginx -s reload -c ~/.nginx/nginx.conf -e ~/.nginx/error.log\n\n# 3. Paste this URL into a Feral Hosting card above and click "Test Connection":\nhttps://YOUR_SERVER.feralhosting.com/YOUR_USERNAME/games/`));
  guide.append(det);

  renderKPI(cloudCfg);
  renderSources();
  renderFiles(cloudCfg);
  cloudPane.append(kpi,cloudWrapPanel,filesWrap,guide);

  internalPane.hidden=(activeSub!=='internal');
  cloudPane.hidden=(activeSub!=='cloud');
  renderSubTabs();
  content.append(modePanel,tabBar,internalPane,cloudPane);
  return;
 }

 if(tab==='analytics'&&typeof window.playarrAnalyticsPage==='function'){
  await window.playarrAnalyticsPage({content,api,el,button,formatSize,notify});
  return;
 }
 if(tab==='downloads'&&typeof window.playarrDownloadsPage==='function'){
  await window.playarrDownloadsPage({content,api,el,button,formatSize,notify});
  return;
 }

 if(tab==='clients'){
  let viewMode='grouped',mode='all',q='',autoLive=true,liveTimer=null;
  const top=el('div',undefined,'row');top.style.marginBottom='16px';top.style.flexWrap='wrap';top.style.gap='8px';
  const kpiWrap=el('div',undefined,'stats');kpiWrap.style.marginBottom='16px';
  const activeWrap=el('div');
  const body=el('div');
  let lastData={summary:{},active_downloads:[],groups:[],clients:[],paired_devices:[]};

  const relTime=iso=>{
   if(!iso)return '—';
   const ms=Date.now()-Date.parse(iso);
   if(!Number.isFinite(ms)||ms<0)return iso.slice(0,19).replace('T',' ');
   const s=Math.floor(ms/1000);
   if(s<60)return s+'s ago';
   const m=Math.floor(s/60);if(m<60)return m+'m ago';
   const h=Math.floor(m/60);if(h<48)return h+'h ago';
   return Math.floor(h/24)+'d ago';
  };
  const fmtSpeed=bps=>{
   if(!bps||bps<=0)return '—';
   const mb=bps/(1024*1024);
   if(mb>=1)return mb.toFixed(1)+' MB/s';
   return (bps/1024).toFixed(0)+' KB/s';
  };
  const regionNames=typeof Intl!=='undefined'&&Intl.DisplayNames?new Intl.DisplayNames(['en'],{type:'region'}):null;
  const countryName=cc=>{
   if(!cc||cc.length!==2)return '';
   const u=cc.toUpperCase();
   try{return regionNames?regionNames.of(u)||u:u}catch{return u}
  };
  const flagBadge=(cc,cObj)=>{
   if(!cc||cc.length!==2)return null;
   const u=cc.toUpperCase(),l=cc.toLowerCase();
   const name=countryName(u);
   const tipParts=[`${name} (${u})`];
   if(cObj?.city)tipParts.push(cObj.city);
   if(cObj?.isp)tipParts.push(cObj.isp);
   const tip=tipParts.join(' · ');
   const img=document.createElement('img');
   img.src=`https://flagcdn.com/w20/${l}.png`;
   img.srcset=`https://flagcdn.com/w40/${l}.png 2x`;
   img.alt=u;
   img.width=20;
   img.height=15;
   img.loading='lazy';
   img.className='flag-img';
   img.title=tip;
   img.onerror=()=>{
    const fb=el('span',u,'chip');
    fb.title=tip;
    img.replaceWith(fb);
   };
   return img;
  };
  const svgIcon=(pathHTML,title,cls='client-type-icon')=>{
   const sp=document.createElement('span');
   sp.className=cls;
   sp.title=title;
   sp.setAttribute('aria-label',title);
   sp.innerHTML=`<svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${pathHTML}</svg>`;
   return sp;
  };
  const clientTypeIcon=c=>{
   const ua=(c.user_agent||'').toLowerCase();
   if(c.is_ps4_app||ua.includes('playarr')||ua.includes('ps4-games-installer')||ua.includes('playstation 4')){
    return svgIcon('<rect x="2" y="6" width="20" height="12" rx="3"/><path d="M6 12h4M8 10v4M15 11h.01M18 13h.01"/>','PS4 Console App','client-type-icon ps4');
   }
   if(ua.includes('curl/')||ua.includes('wget/')||ua.includes('python')||ua.includes('go-http')){
    return svgIcon('<polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/>','CLI / Downloader','client-type-icon cli');
   }
   if(ua.includes('mozilla')||ua.includes('chrome')||ua.includes('safari')||ua.includes('firefox')||ua.includes('edg/')){
    return svgIcon('<circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>','Web Browser','client-type-icon web');
   }
   return svgIcon('<rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/>','Other Client','client-type-icon other');
  };
  const roleBadge=(role,provider)=>{
   const wrap=document.createElement('span');wrap.className='role-badges';
   const r=(role||'').toLowerCase(),p=(provider||'').toLowerCase();
   if(r==='admin'){
    const b=el('span',undefined,'chip chip-icon chip-admin');
    b.append(svgIcon('<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>','Administrator','inline-ico'),document.createTextNode('Admin'));
    wrap.append(b);
   }else if(r){
    const b=el('span',undefined,'chip chip-icon');
    b.append(svgIcon('<path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/>',r,'inline-ico'),document.createTextNode(r.charAt(0).toUpperCase()+r.slice(1)));
    wrap.append(b);
   }
   if(p&&p!==r){
    const label=p==='google'?'Google':p==='local'?'Local':p.charAt(0).toUpperCase()+p.slice(1);
    const b=el('span',undefined,'chip chip-icon');
    const path=p==='google'?'<circle cx="12" cy="12" r="9"/><path d="M12 8v8M8 12h8"/>':'<rect x="3" y="11" width="18" height="10" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>';
    b.append(svgIcon(path,label+' auth','inline-ico'),document.createTextNode(label));
    wrap.append(b);
   }
   return wrap;
  };
  const copyIP=ip=>button('Copy',async()=>{try{await navigator.clipboard.writeText(ip);notify('Copied IP '+ip)}catch{}},'icon-btn');
  const confirmRemoveIP=ip=>new Promise(resolve=>{
   const d=el('dialog',undefined,'hero-dialog confirm-dialog');
   const box=el('div',undefined,'confirm-box');
   const h=el('div',undefined,'inspect-head');
   h.append(el('h3','Confirm Removal'),button('✕',()=>{d.close();resolve(false)},'icon-btn'));
   const msg=el('p',`Are you sure you want to remove IP ${ip} from connection history?`);
   msg.style.margin='12px 0 18px';
   const acts=el('div',undefined,'row');acts.style.justifyContent='flex-end';acts.style.gap='8px';
   const noBtn=button('No',()=>{d.close();resolve(false)});
   const yesBtn=button('Yes, Remove',()=>{d.close();resolve(true)},'danger-btn');
   acts.append(noBtn,yesBtn);
   box.append(h,msg,acts);
   d.append(box);
   d.onclick=e=>{if(e.target===d){d.close();resolve(false)}};
   d.oncancel=()=>{resolve(false)};
   d.onclose=()=>d.remove();
   document.body.append(d);d.showModal();
  });
  const openIPDetails=c=>{
   const d=el('dialog',undefined,'hero-dialog inspect-dialog');
   const head=el('div',undefined,'inspect-head');
   const titleWrap=el('div');titleWrap.style.display='flex';titleWrap.style.alignItems='center';titleWrap.style.gap='8px';titleWrap.style.flexWrap='wrap';
   const dot=el('span',undefined,'status-dot '+(c.online?'online':'offline'));
   titleWrap.append(dot,clientTypeIcon(c),el('h3',c.ip));
   if(c.lan)titleWrap.append(el('span','LAN','chip'));
   else if(c.country){const fb=flagBadge(c.country);if(fb)titleWrap.append(fb,el('span',countryName(c.country),'muted'))}
   else titleWrap.append(el('span','WAN','chip'));
   head.append(titleWrap,button('✕',()=>d.close(),'icon-btn'));
   const bodyWrap=el('div');bodyWrap.style.padding='16px 20px';
   const kpis=el('div',undefined,'stats');kpis.style.marginBottom='14px';
   for(const [v,l] of [
    [formatSize(c.total_downloaded_bytes||0),'downloaded'],
    [fmtSpeed(c.last_speed_bps),'last speed'],
    [fmtSpeed(c.peak_speed_bps),'peak speed'],
    [c.request_count||0,'HTTP requests'],
    [relTime(c.last_seen),'last seen'],
    [relTime(c.first_seen),'first seen']
   ]){
    const st=el('div',undefined,'stat');st.append(el('strong',String(v)),el('span',l));kpis.append(st);
   }
   bodyWrap.append(kpis);
   const metaLines=[];
   if(c.user_name||c.user_email)metaLines.push(`User: ${c.user_name||''}${c.user_email?' <'+c.user_email+'>':''}`);
   if(c.alias)metaLines.push(`Alias: ${c.alias}`);
   if(c.city||c.isp)metaLines.push(`Location: ${[c.city,countryName(c.country),c.isp].filter(Boolean).join(' · ')}`);
   if(c.device_name||c.device_id)metaLines.push(`Console: ${c.device_name||'PS4'}${c.device_id?' ('+c.device_id+')':''}${c.firmware?' · FW '+c.firmware:''}${c.app_version?' · '+c.app_version:''}`);
   if(c.user_agent)metaLines.push(`Agent: ${c.user_agent}`);
   if(c.last_path)metaLines.push(`Last path: ${c.last_path}`);
   if(metaLines.length){
    const mp=el('div',undefined,'panel');mp.style.marginBottom='14px';mp.style.padding='10px 14px';
    for(const line of metaLines){const ln=el('div',line,'muted');ln.style.fontSize='12px';ln.style.marginBottom='3px';mp.append(ln)}
    bodyWrap.append(mp);
   }
   const dls=c.downloads||[];
   bodyWrap.append(el('h3',`Downloaded Games & Packages (${dls.length})`));
   if(!dls.length){
    bodyWrap.append(el('p','No game or PKG downloads (>= 64 KB) recorded from this IP yet.','muted'));
   }else{
    const tbl=el('table',undefined,'sonarr-table');
    tbl.innerHTML='<thead><tr><th>Game / Package</th><th>Type / Version</th><th>Size</th><th>Speed</th><th>Status</th><th>When</th></tr></thead>';
    const tb=el('tbody');
    for(const dl of dls){
     const tr=el('tr');
     const tdG=el('td');tdG.append(el('strong',dl.title||dl.title_id||'PKG'));
     if(dl.title_id)tdG.append(el('div',dl.title_id,'muted'));
     const tdTV=el('td',`${dl.type||'pkg'}${dl.version?' · v'+dl.version:''}`);
     const tdSz=el('td',`${formatSize(dl.bytes||0)}${dl.total_size?' / '+formatSize(dl.total_size):''}`);
     const tdSp=el('td',fmtSpeed(dl.avg_speed_bps));
     const tdSt=el('td');
     const b=el('span',dl.completed?'Completed':'Partial','chip');
     b.style.color=dl.completed?'#34d399':'#fbbf24';
     tdSt.append(b);
     const tdAt=el('td',relTime(dl.at));tdAt.title=dl.at||'';
     tr.append(tdG,tdTV,tdSz,tdSp,tdSt,tdAt);tb.append(tr);
    }
    tbl.append(tb);bodyWrap.append(tbl);
   }
   d.append(head,bodyWrap);
   d.onclick=e=>{if(e.target===d)d.close()};
   d.onclose=()=>d.remove();
   document.body.append(d);d.showModal();
  };

  const actionLabels={client_pkg:'PKG DL',self_update:'Self Update',update_check:'Update Check',feed:'Feed',pkg:'Game PKG',video:'Video',sync:'Sync',pair_req:'Pair Req',activate:'Activated',login:'Login',guide:'Guide',error:'Error',app:'PS4 App'};
  const statusBadge=st=>{
   if(st==='activated'){const b=el('span','Activated','chip');b.style.background='rgba(16,185,129,0.18)';b.style.color='#34d399';b.style.borderColor='rgba(52,211,153,0.45)';return b}
   if(st==='other_user'){const b=el('span','Other user','chip');b.style.background='rgba(245,158,11,0.18)';b.style.color='#fbbf24';b.style.borderColor='rgba(251,191,36,0.45)';return b}
   if(st==='not_activated'){const b=el('span','Not activated','chip');b.style.background='rgba(148,163,184,0.14)';b.style.color='#cbd5e1';return b}
   const b=el('span','Anonymous','chip');b.style.background='rgba(244,63,94,0.15)';b.style.color='#fda4af';b.style.borderColor='rgba(251,113,133,0.35)';return b;
  };
  const matchesFilter=c=>{
   if(mode==='online'&&!c.online)return false;
   if(mode==='ps4'&&!c.is_ps4_app)return false;
   if(mode==='activated'&&c.activation_status!=='activated')return false;
   if(mode==='anon'&&c.user_id)return false;
   if(mode==='pkg'){const acts=c.actions||[];if(!acts.includes('client_pkg')&&!acts.includes('pkg')&&!(c.downloads||[]).length)return false}
   const needle=q.trim().toLowerCase();
   if(needle){
    const dlTxt=(c.downloads||[]).map(d=>`${d.title} ${d.title_id||''}`).join(' ');
    const hay=[c.ip,c.country,c.device_id,c.device_name,c.user_email,c.user_name,c.user_agent,c.last_path,c.app_version,c.firmware,(c.actions||[]).join(' '),dlTxt].filter(Boolean).join(' ').toLowerCase();
    if(!hay.includes(needle))return false;
   }
   return true;
  };

  function renderActive(){
   activeWrap.replaceChildren();
   const list=lastData.active_downloads||[];
   if(!list.length)return;
   const p=el('div',undefined,'panel');
   p.style.marginBottom='16px';
   p.style.borderColor='rgba(56,189,248,0.55)';
   p.append(el('h2',`Active Downloads Live (${list.length})`));
   const tbl=el('table',undefined,'sonarr-table');
   tbl.innerHTML='<thead><tr><th>IP / Country</th><th>User / Console</th><th>Game / Package</th><th>Speed</th><th>Progress</th></tr></thead>';
   const tb=el('tbody');
   for(const d of list){
    const tr=el('tr');
    const tdIP=el('td');
    const ipBtn=el('button',d.ip,'ip-link');ipBtn.type='button';ipBtn.title='Click to view downloaded games';
    ipBtn.onclick=()=>{const rec=(lastData.clients||[]).find(x=>x.ip===d.ip);openIPDetails(rec||{ip:d.ip,country:d.country,user_name:d.user_name,user_email:d.user_email,device_name:d.device_name,online:true,downloads:[]})};
    tdIP.append(ipBtn);
    if(d.country){const fb=flagBadge(d.country);if(fb)tdIP.append(document.createTextNode(' '),fb)}
    const who=d.user_name||d.user_email||d.device_name||'Anonymous';
    const tdWho=el('td',who);
    const tdGame=el('td');tdGame.append(el('strong',d.title||d.title_id||'PKG'));
    if(d.version||d.type)tdGame.append(el('div',`${d.type||''} ${d.version?'v'+d.version:''}`.trim(),'muted'));
    const tdSpd=el('td');tdSpd.append(el('strong',fmtSpeed(d.speed_bps)));
    const tdProg=el('td');
    const bar=el('div');bar.style.height='8px';bar.style.borderRadius='4px';bar.style.background='rgba(255,255,255,0.12)';bar.style.overflow='hidden';bar.style.minWidth='120px';bar.style.marginBottom='4px';
    const fill=el('div');fill.style.height='100%';fill.style.width=(d.progress||0)+'%';fill.style.background='#38bdf8';bar.append(fill);
    tdProg.append(bar,el('small',`${d.progress||0}% · ${formatSize(d.bytes_sent||0)}${d.total_size?' / '+formatSize(d.total_size):''}`,'muted'));
    tr.append(tdIP,tdWho,tdGame,tdSpd,tdProg);tb.append(tr);
   }
   tbl.append(tb);p.append(tbl);activeWrap.append(p);
  }

  function buildIPTable(rows,showUserCol){
   const tbl=el('table',undefined,'sonarr-table');
   tbl.innerHTML='<thead><tr><th>IP / Country</th>'+(showUserCol?'<th>User</th>':'')+'<th>Status / Console</th><th>Bandwidth / Speed</th><th>Downloaded Games</th><th>Activity</th><th>Seen</th><th></th></tr></thead>';
   const tb=el('tbody');
   for(const c of rows){
    const tr=el('tr');
    const tdIP=el('td');
    const ipRow=el('div');ipRow.style.display='flex';ipRow.style.alignItems='center';ipRow.style.gap='6px';ipRow.style.flexWrap='wrap';
    const dot=el('span',undefined,'status-dot '+(c.online?'online':'offline'));
    dot.title=c.online?'Online now (active in last 5 min)':'Offline · last seen '+relTime(c.last_seen);
    const ipBtn=el('button',c.ip,'ip-link');
    ipBtn.type='button';
    ipBtn.title='Click to view downloaded games & details';
    ipBtn.onclick=()=>openIPDetails(c);
    ipRow.append(dot,clientTypeIcon(c),ipBtn);
    if(c.alias)ipRow.append(el('span',c.alias,'alias-chip'));
    const editAlias=el('button','✎','edit-ico-btn');
    editAlias.type='button';
    editAlias.title=c.alias?'Edit alias':'Add alias / label';
    editAlias.onclick=async()=>{
     const next=prompt(`Label / alias for IP ${c.ip} (leave empty to clear):`,c.alias||'');
     if(next===null)return;
     await api('clients/alias','PUT',{ip:c.ip,alias:next.trim()});
     notify(next.trim()?`Saved alias "${next.trim()}" for ${c.ip}`:`Cleared alias for ${c.ip}`);
     await loadClients();
    };
    ipRow.append(editAlias);
    if(c.lan){
     const lan=el('span','LAN','chip');lan.title='Local network IP (private LAN)';ipRow.append(lan);
    }else if(c.country){
     const fb=flagBadge(c.country,c);if(fb)ipRow.append(fb);
    }else{
     const wan=el('span','WAN','chip');wan.title='Public internet IP (country not resolved yet)';ipRow.append(wan);
    }
    ipRow.append(copyIP(c.ip));
    tdIP.append(ipRow);
    if(c.city||c.isp){
     const loc=el('div',[c.city,c.isp].filter(Boolean).join(' · '),'muted');
     loc.style.fontSize='11px';loc.style.maxWidth='240px';loc.style.overflow='hidden';loc.style.textOverflow='ellipsis';loc.style.whiteSpace='nowrap';
     tdIP.append(loc);
    }
    if(c.user_agent){
     const ua=el('div',c.user_agent,'muted');ua.style.fontSize='11px';ua.style.maxWidth='210px';ua.style.overflow='hidden';ua.style.textOverflow='ellipsis';ua.style.whiteSpace='nowrap';ua.title=c.user_agent;
     tdIP.append(ua);
    }

    const tdSt=el('td');
    tdSt.append(statusBadge(c.activation_status||'anonymous'));
    const verParts=[];
    if(c.app_version)verParts.push(c.app_version);
    if(c.firmware)verParts.push('FW '+c.firmware);
    if(c.device_id||c.device_name||verParts.length){
     const dInfo=el('div',`${c.device_name||'PS4'}${c.device_id?' · '+c.device_id:''}${verParts.length?' · '+verParts.join(' '):''}`,'muted');
     dInfo.style.fontSize='11px';dInfo.style.marginTop='3px';tdSt.append(dInfo);
    }

    const tdBw=el('td');
    if(c.total_downloaded_bytes>0){
     tdBw.append(el('strong',formatSize(c.total_downloaded_bytes)));
     const spdParts=[];
     if(c.last_speed_bps>0)spdParts.push('last '+fmtSpeed(c.last_speed_bps));
     if(c.peak_speed_bps>0)spdParts.push('peak '+fmtSpeed(c.peak_speed_bps));
     if(spdParts.length)tdBw.append(el('div',spdParts.join(' · '),'muted'));
    }else{
     const rc=c.request_count||0;
     const rq=el('span',`— (${rc} ${rc===1?'request':'requests'})`,'muted');
     rq.title='No PKG downloads >= 64 KB recorded yet · '+rc+' HTTP requests to the server';
     tdBw.append(rq);
    }

    const tdGames=el('td');
    const dls=c.downloads||[];
    if(!dls.length){
     tdGames.append(el('span',c.last_path||'—','muted'));
    }else{
     const renderDl=d=>{
      const ln=el('div');ln.style.fontSize='12px';ln.style.marginBottom='3px';
      ln.append(el('strong',d.title||d.title_id||'PKG'));
      const meta=[];
      if(d.version)meta.push('v'+d.version);
      meta.push(formatSize(d.bytes||0));
      if(d.avg_speed_bps>0)meta.push(fmtSpeed(d.avg_speed_bps));
      meta.push(relTime(d.at));
      ln.append(el('span',' · '+meta.join(' · '),'muted'));
      return ln;
     };
     for(const d of dls.slice(0,2))tdGames.append(renderDl(d));
     if(dls.length>2){
      const det=el('details');
      const sum=el('summary',`+${dls.length-2} more downloads`);sum.style.cursor='pointer';sum.style.fontSize='11px';sum.style.opacity='0.8';
      det.append(sum);
      for(const d of dls.slice(2))det.append(renderDl(d));
      tdGames.append(det);
     }
    }

    const tdActTags=el('td');
    const tagWrap=el('div');tagWrap.style.display='flex';tagWrap.style.flexWrap='wrap';tagWrap.style.gap='4px';
    const acts=c.actions||[];
    if(!acts.length)tagWrap.append(el('span','—','muted'));
    for(const a of acts){
     const ch=el('span',actionLabels[a]||a,'chip');
     ch.style.fontSize='10px';ch.style.padding='2px 6px';
     if(a==='client_pkg'){ch.style.background='rgba(56,189,248,0.2)';ch.style.color='#7dd3fc'}
     tagWrap.append(ch);
    }
    tdActTags.append(tagWrap);

    const tdTime=el('td');
    const tLast=el('div',relTime(c.last_seen));tLast.title='Last seen: '+(c.last_seen||'');
    const tFirst=el('div','first: '+relTime(c.first_seen),'muted');tFirst.style.fontSize='11px';tFirst.title='First seen: '+(c.first_seen||'');
    tdTime.append(tLast,tFirst);

    const tdDel=el('td');
    const rmBtn=el('button','×','remove-x-btn');
    rmBtn.type='button';
    rmBtn.title='Remove';
    rmBtn.setAttribute('aria-label','Remove IP '+c.ip);
    rmBtn.onclick=async()=>{
     const ok=await confirmRemoveIP(c.ip);
     if(!ok)return;
     await api('clients?ip='+encodeURIComponent(c.ip),'DELETE');
     notify('Removed '+c.ip);
     await loadClients();
    };
    tdDel.append(rmBtn);

    tr.append(tdIP);
    if(showUserCol){
     const tdU=el('td');
     if(c.user_id){
      tdU.append(el('div',c.user_name||c.user_email||c.user_id));
      if(c.user_email)tdU.append(el('small',c.user_email,'muted'));
     }else{
      tdU.append(el('span','Anonymous','muted'));
     }
     tr.append(tdU);
    }
    tr.append(tdSt,tdBw,tdGames,tdActTags,tdTime,tdDel);
    tb.append(tr);
   }
   tbl.append(tb);
   return tbl;
  }

  function renderClients(){
   const s=lastData.summary||{};
   kpiWrap.replaceChildren();
   for(const [v,lbl] of [
    [s.online_total||0,`online (${s.online_web||0} web · ${s.online_ps4||0} PS4)`],
    [s.total_ips||0,'unique IPs'],
    [s.paired_consoles||0,'activated consoles'],
    [s.active_downloads||0,'active downloads'],
    [formatSize(s.total_downloaded_bytes||0),'total bandwidth'],
    [s.anonymous_ips||0,'anonymous IPs']
   ]){
    const st=el('div',undefined,'stat');st.append(el('strong',String(v)),el('span',lbl));kpiWrap.append(st);
   }
   renderActive();
   body.replaceChildren();
   if(viewMode==='grouped'){
    const groups=lastData.groups||[];
    let shownGroups=0;
    for(const g of groups){
     const filteredIPs=(g.ips||[]).filter(matchesFilter);
     if(!filteredIPs.length)continue;
     shownGroups++;
     const card=el('div',undefined,'panel');card.style.marginBottom='16px';
     const hdr=el('div');hdr.style.display='flex';hdr.style.justifyContent='space-between';hdr.style.alignItems='center';hdr.style.flexWrap='wrap';hdr.style.gap='10px';hdr.style.marginBottom='10px';
     const left=el('div');
     const titleLine=el('div');titleLine.style.display='flex';titleLine.style.alignItems='center';titleLine.style.gap='8px';titleLine.style.flexWrap='wrap';
     if(g.anonymous){
      const gd=el('span',undefined,'status-dot '+(g.online_count>0?'online':'offline'));
      gd.title=g.online_count>0?`${g.online_count} IP(s) online`:'Offline';
      titleLine.append(gd,el('h2','Anonymous / No Account'));
      const warn=el('span','Unlinked public traffic','chip');warn.style.background='rgba(244,63,94,0.16)';warn.style.color='#fda4af';titleLine.append(warn);
     }else{
      const gd=el('span',undefined,'status-dot '+(g.online_count>0?'online':'offline'));
      gd.title=g.online_count>0?`${g.online_count} IP(s) online`:'Offline';
      titleLine.append(gd,el('h2',g.user_name||g.user_email||g.user_id),roleBadge(g.user_role,g.user_provider));
      if(g.activated_count>0){
       const act=el('span',`${g.activated_count} console${g.activated_count===1?'':'s'} activated`,'chip');
       act.style.background='rgba(16,185,129,0.18)';act.style.color='#34d399';titleLine.append(act);
      }else{
       const na=el('span','No console activated','chip');na.style.background='rgba(148,163,184,0.14)';na.style.color='#cbd5e1';titleLine.append(na);
      }
     }
     left.append(titleLine);
     if(!g.anonymous&&g.user_email)left.append(el('div',g.user_email,'muted'));
     if(g.anonymous)left.append(el('div','Visitors who downloaded the public PKG, viewed /guide, or hit feeds without logging in or pairing a console.','muted'));
     const right=el('div',`${filteredIPs.length} IP${filteredIPs.length===1?'':'s'} · ${g.total_downloaded_bytes?formatSize(g.total_downloaded_bytes)+' · ':''}${g.total_requests||0} reqs · last ${relTime(g.last_seen)}`,'muted');
     hdr.append(left,right);
     card.append(hdr);

     if(!g.anonymous&&(g.activated_devices||[]).length){
      const dStrip=el('div');dStrip.style.display='flex';dStrip.style.flexWrap='wrap';dStrip.style.gap='8px';dStrip.style.marginBottom='10px';
      for(const d of g.activated_devices){
       const info=`${d.name||d.id} (${d.id})${d.app_version?' · '+d.app_version:''}${d.firmware?' · FW '+d.firmware:''} · ${d.installed_count||0} games`;
       const chip=el('span',info,'chip');chip.style.fontSize='12px';dStrip.append(chip);
      }
      card.append(dStrip);
     }
     card.append(buildIPTable(filteredIPs,false));
     body.append(card);
    }
    if(!shownGroups){
     const empty=el('div',undefined,'panel');
     empty.append(el('p','No matching connections recorded yet.','muted'));
     body.append(empty);
    }
   }else{
    const rows=(lastData.clients||[]).filter(matchesFilter);
    const panel=el('div',undefined,'panel');
    panel.append(el('h2',`All Connections (${rows.length})`));
    if(!rows.length)panel.append(el('p','No matching connections recorded yet.','muted'));
    else panel.append(buildIPTable(rows,true));
    body.append(panel);
   }
  }

  async function loadClients(){
   lastData=await api('clients');
   renderClients();
   if(liveTimer){clearTimeout(liveTimer);liveTimer=null}
   if(autoLive&&document.body.contains(body)&&location.search.includes('tab=clients')){
    const delay=(lastData.active_downloads||[]).length?3000:15000;
    liveTimer=setTimeout(loadClients,delay);
   }
  }

  const viewSel=el('select');
  for(const [v,lbl] of [['grouped','Grouped by User'],['flat','Flat IP List']]){
   const o=el('option',lbl);o.value=v;viewSel.append(o);
  }
  viewSel.onchange=()=>{viewMode=viewSel.value;renderClients()};

  const filterSel=el('select');
  for(const [v,lbl] of [['all','All connections'],['online','Online now'],['ps4','PS4 App only'],['activated','Activated consoles'],['anon','Anonymous / No account'],['pkg','PKG / Game downloaders']]){
   const o=el('option',lbl);o.value=v;filterSel.append(o);
  }
  filterSel.onchange=()=>{mode=filterSel.value;renderClients()};
  const search=el('input');search.type='search';search.placeholder='Filter IP, country, user, game, console…';search.style.minWidth='260px';
  search.oninput=()=>{q=search.value;renderClients()};
  const liveLbl=el('label');liveLbl.style.display='flex';liveLbl.style.alignItems='center';liveLbl.style.gap='6px';liveLbl.style.fontSize='13px';
  const liveChk=el('input');liveChk.type='checkbox';liveChk.checked=true;
  liveChk.onchange=()=>{autoLive=liveChk.checked;if(autoLive)loadClients();else if(liveTimer){clearTimeout(liveTimer);liveTimer=null}};
  liveLbl.append(liveChk,document.createTextNode('Live refresh'));
  const refreshBtn=button('Refresh',loadClients,'primary');
  const geoBtn=button('Retry Geo-IP',async()=>{
   const r=await api('clients/geo-refresh','POST',{});
   notify(`Queued ${r.queued||0} WAN IP(s) for Geo-IP refresh.`);
   setTimeout(loadClients,2500);
  });
  const clearBtn=button('Clear History',async()=>{
   if(!confirm('Clear all recorded client IP history?'))return;
   await api('clients?all=1','DELETE');
   notify('Connection history cleared.');
   await loadClients();
  });
  top.append(viewSel,filterSel,search,liveLbl,geoBtn,refreshBtn,clearBtn);
  content.append(top,kpiWrap,activeWrap,body);
  await loadClients();
  return;
 }
 if(tab==='audit'){
  const top=el('div',undefined,'row');top.style.marginBottom='16px';
  const kpiWrap=el('div',undefined,'stats');kpiWrap.style.marginBottom='16px';
  const body=el('div');
  const copyBtn=p=>button('Copy Path',async()=>{try{await navigator.clipboard.writeText(p);notify('Copied path.')}catch{}},'icon-btn');
  async function loadAudit(verify){
   body.replaceChildren(el('p',verify?'Verifying PKG headers on disk…':'Analyzing library…','muted'));
   const data=await api('audit'+(verify?'?verify=1':''),'GET',undefined,true);
   const s=data.summary||{};const d=data.disk_usage||{};
   kpiWrap.replaceChildren();
   for(const [v,lbl] of [
    [s.total_packages||0,'total packages'],
    [s.duplicate_groups||0,'duplicate groups'],
    [s.superseded_updates||0,'old update sets'],
    [s.orphan_count||0,'orphan updates/DLC'],
    [s.verified_headers?(s.corrupt_count||0):'—','corrupt / missing'],
    [formatSize(s.reclaimable_bytes||0),'reclaimable space']
   ]){
    const st=el('div',undefined,'stat');st.append(el('strong',String(v)),el('span',lbl));kpiWrap.append(st);
   }
   body.replaceChildren();
   // Disk usage breakdown
   const diskPanel=el('div',undefined,'panel');diskPanel.append(el('h2','Storage Breakdown'));
   const dGrid=el('div',undefined,'stats');
   for(const [b,lbl] of [[d.library_bytes,'PKG Library'],[d.media_streams_bytes,'HLS Video Cache'],[d.saves_bytes,'Cloud Saves'],[d.client_pkg_bytes,'Client PKG Mirror']]){
    const st=el('div',undefined,'stat');st.append(el('strong',formatSize(b||0)),el('span',lbl));dGrid.append(st);
   }
   diskPanel.append(dGrid);body.append(diskPanel);

   // Integrity Issues
   const intPanel=el('div',undefined,'panel');intPanel.append(el('h2','Integrity Check (PKG Headers)'));
   const issues=data.integrity_issues||[];
   if(!s.verified_headers){
    intPanel.append(el('p','Click "Verify PKG Headers" above to check magic bytes (\\x7fCNT), file existence, and exact size on disk.','muted'));
   }else if(!issues.length){
    intPanel.append(el('p','All packages passed header and size verification.','success'));
   }else{
    const tbl=el('table',undefined,'sonarr-table');tbl.innerHTML='<thead><tr><th>Title</th><th>Issue</th><th>Size</th><th>Path</th></tr></thead>';
    const tb=el('tbody');
    for(const it of issues){
     const tr=el('tr');const tdP=el('td');tdP.append(el('div',it.path,'pkg-path'),copyBtn(it.path));
     tr.append(el('td',`${it.name} (${it.title_id||'—'})`),el('td',it.issue),el('td',formatSize(it.size||0)),tdP);tb.append(tr);
    }
    tbl.append(tb);intPanel.append(tbl);
   }
   body.append(intPanel);

   // Duplicates
   const dupPanel=el('div',undefined,'panel');dupPanel.append(el('h2','Duplicate Packages'));
   const dups=data.duplicates||[];
   if(!dups.length){dupPanel.append(el('p','No duplicate packages detected.','muted'));}
   else{
    const tbl=el('table',undefined,'sonarr-table');tbl.innerHTML='<thead><tr><th>Title</th><th>Type / Ver</th><th>Reclaimable</th><th>Files</th></tr></thead>';
    const tb=el('tbody');
    for(const g of dups){
     const tr=el('tr');const tdF=el('td');
     for(const f of g.files){const row=el('div');row.style.marginBottom='4px';row.append(el('span',`${formatSize(f.size)} · `,'muted'),el('span',f.path,'pkg-path'),document.createTextNode(' '),copyBtn(f.path));tdF.append(row)}
     tr.append(el('td',`${g.name} (${g.title_id})`),el('td',`${g.type} / ${g.version||'—'}`),el('td',formatSize(g.reclaimable_bytes)),tdF);tb.append(tr);
    }
    tbl.append(tb);dupPanel.append(tbl);
   }
   body.append(dupPanel);

   // Superseded Updates
   const updPanel=el('div',undefined,'panel');updPanel.append(el('h2','Superseded (Older) Updates'));
   const sups=data.superseded_updates||[];
   if(!sups.length){updPanel.append(el('p','No older superseded updates found.','muted'));}
   else{
    const tbl=el('table',undefined,'sonarr-table');tbl.innerHTML='<thead><tr><th>Game</th><th>Latest</th><th>Reclaimable</th><th>Older Files</th></tr></thead>';
    const tb=el('tbody');
    for(const u of sups){
     const tr=el('tr');const tdF=el('td');
     for(const f of u.older_updates){const row=el('div');row.style.marginBottom='4px';row.append(el('span',`v${f.version} (${formatSize(f.size)}) · `,'muted'),el('span',f.path,'pkg-path'),document.createTextNode(' '),copyBtn(f.path));tdF.append(row)}
     tr.append(el('td',`${u.name} (${u.title_id})`),el('td',`v${u.latest_version}`),el('td',formatSize(u.reclaimable_bytes)),tdF);tb.append(tr);
    }
    tbl.append(tb);updPanel.append(tbl);
   }
   body.append(updPanel);

   // Orphans
   const orpPanel=el('div',undefined,'panel');orpPanel.append(el('h2','Orphan Updates & DLC (No Base Game)'));
   const orps=data.orphans||[];
   if(!orps.length){orpPanel.append(el('p','Every update and DLC matches a base game in your library.','muted'));}
   else{
    const tbl=el('table',undefined,'sonarr-table');tbl.innerHTML='<thead><tr><th>Name</th><th>Title ID</th><th>Type / Ver</th><th>Size</th><th>Path</th></tr></thead>';
    const tb=el('tbody');
    for(const o of orps){
     const tr=el('tr');const tdP=el('td');tdP.append(el('div',o.path,'pkg-path'),copyBtn(o.path));
     tr.append(el('td',o.name),el('td',o.title_id),el('td',`${o.type} / ${o.version||'—'}`),el('td',formatSize(o.size)),tdP);tb.append(tr);
    }
    tbl.append(tb);orpPanel.append(tbl);
   }
   body.append(orpPanel);
  }
  top.append(
   button('Refresh Audit',()=>loadAudit(false)),
   button('Verify PKG Headers on Disk',()=>loadAudit(true),'primary')
  );
  content.append(top,kpiWrap,body);
  await loadAudit(false);
  return;
 }

 if(tab==='users'){
  const topBar=el('div',undefined,'row');topBar.style.marginBottom='16px';
  topBar.append(button('Google Sign-In & Multi-User Settings →',()=>{location.href='/admin?tab=general'}),button('Consoles →',()=>{location.href='/consoles'}));
  content.append(topBar);
  const statsWrap=el('div',undefined,'stats');statsWrap.style.marginBottom='16px';
  content.append(statsWrap);
  const addPanel=el('form',undefined,'panel');
  addPanel.append(el('h2','Create User Account'));
  const grid=el('div',undefined,'form-grid');
  const uName=field(grid,'Display name','','text');
  const uEmail=field(grid,'Email / username','','text');
  const uPass=field(grid,'Password (min 12 chars)','','password');
  const uRoleLbl=el('label','Role');const uRole=el('select');
  for(const [val,txt] of [['user','User (own consoles & saves)'],['admin','Administrator (full access)']]){const o=el('option',txt);o.value=val;uRole.append(o)}
  uRoleLbl.append(uRole);grid.append(uRoleLbl);
  addPanel.append(grid,button('+ Create User',undefined,'primary'));
  const listPanel=el('div',undefined,'panel');
  listPanel.append(el('h2','All Accounts'),el('p','The first account created via the container setup URL is always the primary Administrator.','muted'));
  const listHost=el('div');listPanel.append(listHost);
  async function loadUsersTable(){
   const users=await api('users');
   const admins=users.filter(u=>u.role==='admin').length;
   const googleCount=users.filter(u=>u.provider==='google').length;
   const totalConsoles=users.reduce((s,u)=>s+(Number(u.consoles)||0),0);
   statsWrap.replaceChildren();
   for(const [n,lbl] of [[users.length,'total accounts'],[admins,'administrators'],[googleCount,'Google accounts'],[totalConsoles,'linked consoles']]){
    const st=el('div',undefined,'stat');st.append(el('strong',n),el('span',lbl));statsWrap.append(st);
   }
   listHost.replaceChildren();
   const tbl=el('table',undefined,'sonarr-table');
   tbl.innerHTML='<thead><tr><th>User</th><th>Provider</th><th>Role</th><th>Consoles</th><th>Actions</th></tr></thead>';
   const tb=el('tbody');
   for(const u of users){
    const tr=el('tr');
    const tdUser=el('td');
    tdUser.append(el('div',u.name||u.email,u.primary?'src-pkg':''));
    if(u.email&&u.email!==u.name)tdUser.append(el('div',u.email,'pkg-path'));
    if(u.primary)tdUser.append(el('span','Primary Setup Admin','save-badge info'));
    else if(u.grace_expired)tdUser.append(el('span','Inactive (Unverified)','save-badge warn'));
    else if(u.email_verified===false)tdUser.append(el('span',`Unverified (${u.days_left||0}d left)`,'save-badge warn'));
    else tdUser.append(el('span','Verified','save-badge synced'));
    const tdProv=el('td',u.provider==='admin-setup'?'Admin Setup':u.provider==='google'?'Google':'Local');
    const tdRole=el('td');
    if(u.primary){
     tdRole.append(el('span','admin','save-badge synced'));
    }else{
     const sel=el('select');sel.style.width='auto';
     for(const r of ['user','admin']){const o=el('option',r);o.value=r;if(u.role===r)o.selected=true;sel.append(o)}
     sel.onchange=async()=>{
      await api('users','PUT',{id:u.id,role:sel.value});
      notify(`Updated role for ${u.email} to ${sel.value}.`);
      await loadUsersTable();
     };
     tdRole.append(sel);
    }
    const tdCon=el('td');
    const conLink=el('a',String(u.consoles||0),'link-chip');conLink.href='/consoles';
    tdCon.append(conLink);
    const tdAct=el('td');
    const aw=el('div',undefined,'row-actions');
    if(u.primary){
     aw.append(button('Security Settings',()=>{location.href='/admin?tab=general'},'icon-btn'));
    }else{
     if(u.email_verified===false){
      aw.append(button('Mark Verified',async()=>{
       await api('users','PUT',{id:u.id,email_verified:true});
       notify(`Marked ${u.email} as verified.`);
       await loadUsersTable();
      },'icon-btn'));
     }
     if(u.provider!=='google'){
      aw.append(button('Reset Password',async()=>{
       const np=prompt(`Enter new password (min 12 chars) for ${u.email}:`);
       if(!np)return;
       await api('users','PUT',{id:u.id,password:np});
       notify(`Password updated for ${u.email}.`);
      },'icon-btn'));
     }
     aw.append(button('Delete',async()=>{
      if(!confirm(`Delete user "${u.email}"?`))return;
      await api('users?id='+encodeURIComponent(u.id),'DELETE');
      notify(`Deleted user ${u.email}.`);
      await loadUsersTable();
     },'icon-btn'));
    }
    tdAct.append(aw);
    tr.append(tdUser,tdProv,tdRole,tdCon,tdAct);tb.append(tr);
   }
   tbl.append(tb);listHost.append(tbl);
  }
  addPanel.onsubmit=async e=>{
   e.preventDefault();
   try{
    await api('users','POST',{name:uName.value.trim(),email:uEmail.value.trim(),password:uPass.value,role:uRole.value});
    uName.value='';uEmail.value='';uPass.value='';uRole.value='user';
    notify('User account created.');
    await loadUsersTable();
   }catch(err){notify(err.message,true)}
  };
  const invPanel=el('div',undefined,'panel');invPanel.style.marginTop='16px';
  invPanel.append(el('h2','Invite Share Codes'),el('p','Optional registration share codes with expiry and usage tracking.','muted'));
  const invRow=el('div',undefined,'row');invRow.style.gap='8px';invRow.style.flexWrap='wrap';invRow.style.marginBottom='12px';
  const invNote=el('input');invNote.type='text';invNote.placeholder='Note (e.g. Friend PS4)';
  const invTTL=el('input');invTTL.type='number';invTTL.value='24';invTTL.min='1';invTTL.max='720';invTTL.style.width='90px';invTTL.title='Expiry hours';
  const invUses=el('input');invUses.type='number';invUses.value='1';invUses.min='1';invUses.max='100';invUses.style.width='80px';invUses.title='Max uses';
  const invHost=el('div');
  async function loadInvites(){
   const list=(await api('invites'))||[];
   invHost.replaceChildren();
   if(!list.length){invHost.append(el('p','No invite codes generated yet.','muted'));return}
   const tbl=el('table',undefined,'sonarr-table');
   tbl.innerHTML='<thead><tr><th>Code</th><th>Note</th><th>Uses</th><th>Expires</th><th></th></tr></thead>';
   const tb=el('tbody');
   for(const inv of list){
    const tr=el('tr');
    const tdC=el('td');tdC.append(el('code',inv.code));
    const link=`${location.origin}/login?tab=register&invite=${encodeURIComponent(inv.code)}`;
    const tdActs=el('td');tdActs.style.display='flex';tdActs.style.gap='6px';tdActs.style.alignItems='center';
    tdActs.append(
     button('Copy Code',async()=>{try{await navigator.clipboard.writeText(inv.code);notify('Copied '+inv.code)}catch{}},'icon-btn'),
     button('Copy Link',async()=>{try{await navigator.clipboard.writeText(link);notify('Copied invite link')}catch{}},'icon-btn')
    );
    const del=el('button','×','remove-x-btn');del.type='button';del.title='Revoke invite code';
    del.onclick=async()=>{await api('invites?code='+encodeURIComponent(inv.code),'DELETE');notify('Revoked '+inv.code);await loadInvites()};
    tdActs.append(del);
    tr.append(tdC,el('td',inv.note||'—'),el('td',`${inv.used_count||0} / ${inv.max_uses||1}`),el('td',inv.expires_at?new Date(inv.expires_at).toLocaleString():'Never'),tdActs);
    tb.append(tr);
   }
   tbl.append(tb);invHost.append(tbl);
  }
  invRow.append(invNote,invTTL,el('span','h','muted'),invUses,el('span','uses','muted'),button('+ Generate Code',async()=>{
   const created=await api('invites','POST',{note:invNote.value.trim(),ttl_hours:Number(invTTL.value)||24,max_uses:Number(invUses.value)||1});
   invNote.value='';notify('Generated invite code '+created.code);await loadInvites();
  },'primary'));
  invPanel.append(invRow,invHost);
  content.append(addPanel,listPanel,invPanel);
  await loadUsersTable();
  await loadInvites();
  return;
 }

 if(tab==='logs'){
  const modeRow=el('div',undefined,'row');modeRow.style.marginBottom='12px';
  const apiPanel=el('div',undefined,'panel');apiPanel.hidden=true;
  const apiBar=el('div',undefined,'logs-toolbar');
  const anonWrap=el('label','Anonymize IPs & queries for debugging');
  const anonChk=el('input');anonChk.type='checkbox';anonChk.checked=true;anonWrap.append(anonChk);
  const apiPre=el('pre',undefined,'server-log');apiPre.setAttribute('role','log');
  let apiLines=[];
  async function loadApiLogs(){
   try{
    const list=await api('api-logs'+(anonChk.checked?'?anon=1':''),'GET',undefined,true);
    apiLines=list.map(e=>`${e.time} [${e.status}] ${e.method} ${e.path} (${e.ip}) ${e.duration_ms}ms`);
    apiPre.textContent=apiLines.join('\n')||'No API access logs recorded yet.';
    apiPre.scrollTop=apiPre.scrollHeight;
   }catch{}
  }
  anonChk.addEventListener('change',loadApiLogs);
  apiBar.append(anonWrap,button('Download API Logs',()=>{
   const blob=new Blob([apiLines.join('\n')],{type:'text/plain;charset=utf-8'});
   const a=document.createElement('a');a.href=URL.createObjectURL(blob);a.download='playarr-api-access.log';a.click();URL.revokeObjectURL(a.href);
  },'primary'));
  apiPanel.append(apiBar,apiPre);
  modeRow.append(
   button('Server Logs',()=>{logPanel.hidden=false;apiPanel.hidden=true;vidPanel.hidden=true},'primary'),
   button('API Access Logs',()=>{logPanel.hidden=true;apiPanel.hidden=false;vidPanel.hidden=true;loadApiLogs()}),
   button('Video Logs',()=>{logPanel.hidden=true;apiPanel.hidden=true;vidPanel.hidden=false;loadVidLogs()})
  );
  const vidPanel=el('div',undefined,'panel');vidPanel.hidden=true;
  const vidPre=el('pre',undefined,'server-log');vidPre.setAttribute('role','log');
  async function loadVidLogs(){
   try{
    const list=await api('video-logs','GET',undefined,true);
    vidPre.textContent=list.length?list.map(e=>`${e.time} [${e.status}] id=${e.video_id} ip=${e.ip} cached=${e.cached} ${e.duration_ms}ms${e.error?'\n  ERROR: '+e.error:''}${e.stack?'\n  STACK:\n'+e.stack:''}`).join('\n---\n'):'No video stream logs yet.';
    vidPre.scrollTop=vidPre.scrollHeight;
   }catch{}
  }
  vidPanel.append(button('Refresh Video Logs',loadVidLogs,'primary'),vidPre);
  content.append(modeRow,apiPanel,vidPanel);
  const logPanel=el('div',undefined,'panel'),bar=el('div',undefined,'logs-toolbar'),info=el('span',undefined,'muted'),btns=el('div',undefined,'row');
  const filter=el('select');filter.style.width='auto';
  for(const lvl of [['','All Levels'],['error','Errors'],['warn','Warnings'],['info','Info']]) {const o=el('option',lvl[1]);o.value=lvl[0];filter.append(o)}
  const logs=el('pre',undefined,'server-log');logs.setAttribute('role','log');logs.setAttribute('aria-label','Server log');logs.setAttribute('aria-live','off');logs.tabIndex=0;
  let lastPrune=Number(localStorage.getItem('ps4_log_prune_at')||0),rawLines=[];
  const weekMs=7*24*3600*1000;
  if(!lastPrune||Date.now()-lastPrune>weekMs){lastPrune=Date.now();localStorage.setItem('ps4_log_prune_at',String(lastPrune))}
  info.textContent=`Weekly prune active · Last pruned: ${new Date(lastPrune).toLocaleDateString()}`;
  function renderLogs(){
   const f=filter.value;
   const shown=f?rawLines.filter(l=>l.toLowerCase().includes(f)):rawLines;
   const text=shown.join('\n')||'No matching log entries.';
   if(logs.textContent!==text){logs.textContent=text;logs.scrollTop=logs.scrollHeight}
  }
  filter.addEventListener('change',renderLogs);
  btns.append(
   filter,
   button('Download Logs',()=>{
    const blob=new Blob([rawLines.join('\n')],{type:'text/plain;charset=utf-8'});
    const a=document.createElement('a');a.href=URL.createObjectURL(blob);a.download='playarr-server.log';a.click();URL.revokeObjectURL(a.href);
   },'primary'),
   button('Prune Now',()=>{
    localStorage.setItem('ps4_log_prune_at',String(Date.now()));
    rawLines=[];renderLogs();
    info.textContent=`Weekly prune active · Last pruned: ${new Date().toLocaleDateString()}`;
    notify('Logs pruned for this week.');
   })
  );
  bar.append(info,btns);logPanel.append(bar,logs);content.append(logPanel);
  async function refreshLogs(){if(refreshing)return;refreshing=true;try{rawLines=await api('logs','GET',undefined,true);renderLogs()}catch(e){notify(e.message,true)}finally{refreshing=false}}
  await refreshLogs();setInterval(refreshLogs,2000);return;
 }

 const c=await api('settings');feedURLs=await api('feeds');
 if(tab==='status'||tab==='tasks'){
  const statusPanel=el('div',undefined,'panel'),scan=scanProgress(),stats=el('div',undefined,'stats'),actions=el('div',undefined,'row');scan.box.className='';
  actions.append(button('Scan now',async()=>{await api('scan','POST',{force:false});await refresh()},'primary'),button('Read all packages again',async()=>{await api('scan','POST',{force:true});await refresh()}),button('Stop scan',async()=>{await api('scan/cancel','POST',{});notify('Stopping the scan. Packages already in the library stay available.');await refresh()}));
  statusPanel.append(scan.box,stats,actions);content.append(statusPanel);
  if(tab==='tasks'){
   const modeBanner=el('div',undefined,'tasks-mode-banner');
   const modeText=el('span','Active Storage Mode: loading…');
   const modeLink=el('a','Configure in Storage →');modeLink.href='/admin?tab=storage';
   modeBanner.append(modeText,modeLink);
   content.append(modeBanner);
   api('cloud','GET',undefined,true).then(cd=>{
    const lbl={both:'Both (Internal NAS + Cloud)',internal:'Internal Storage Only',cloud:'Cloud Storage Only'};
    const act=(cd.sources||[]).filter(s=>s.enabled).length;
    modeText.textContent=`Active Storage Mode: ${lbl[cd.storage_mode]||'Both'} (${act} active cloud source${act===1?'':'s'}) — all scan, artwork & HLS tasks follow this setting.`;
   }).catch(()=>{});
   const tp=el('div',undefined,'panel');
   tp.append(el('h2','Scheduled Tasks'));
   const tbl=el('table',undefined,'sonarr-table tasks-table');
   tbl.innerHTML='<thead><tr><th>Name</th><th>Interval</th><th>Mode</th><th>Action</th></tr></thead>';
   const tb=el('tbody');
   tbl.append(tb);tp.append(tbl);content.append(tp);
   const taskViews=new Map();
   function ensureTaskRow(tk){
    if(taskViews.has(tk.id))return taskViews.get(tk.id);
    const tr=el('tr',undefined,'task-main-row');
    tr.append(el('td',tk.name),el('td',tk.interval),el('td',tk.force?'Overwrite All':'Missing Only'));
    const td=el('td');
    const runBtn=button('▶ Run',async()=>{
     await api(tk.endpoint,'POST',{force:Boolean(tk.force)});
     notify(`Started: ${tk.name}`);
     await refreshTasks();
    },'primary');
    td.append(runBtn);tr.append(td);
    const dtr=el('tr',undefined,'task-detail-row');
    const dtd=el('td');dtd.colSpan=4;
    const head=el('div',undefined,'task-status-head');
    const badge=el('span','Idle','badge');
    const counts=el('span','','muted');
    const barWrap=el('div',undefined,'task-bar');
    const barFill=el('div',undefined,'task-bar-fill');
    barWrap.append(barFill);
    const miniLog=el('pre','','task-mini-log');
    head.append(badge,counts);
    dtd.append(head,barWrap,miniLog);
    dtr.append(dtd);
    tb.append(tr,dtr);
    const view={runBtn,badge,counts,barFill,miniLog,dtr};
    taskViews.set(tk.id,view);
    return view;
   }
   function updateTaskView(tk){
    const v=ensureTaskRow(tk);
    const s=tk.status||{phase:'idle',done:0,total:0,logs:[]};
    const running=Boolean(s.running);
    const phase=s.phase||'idle';
    const pct=s.total>0?Math.min(100,Math.round((s.done/s.total)*100)):(running?35:phase==='complete'?100:0);
    v.runBtn.disabled=running;
    v.badge.textContent=running?'Running':phase==='complete'?'Complete':phase==='failed'?'Failed':phase==='cancelled'?'Stopped':'Idle';
    v.badge.className='badge '+(running?'type-update':phase==='complete'?'type-game':phase==='failed'?'type-dlc':'type-unknown');
    const parts=[];
    if(s.total>0)parts.push(`${s.done} / ${s.total} (${pct}%)`);
    if(s.current)parts.push(s.current);
    v.counts.textContent=parts.join(' · ');
    v.barFill.style.width=`${pct}%`;
    v.barFill.className='task-bar-fill'+(running?' running':phase==='complete'?' done':phase==='failed'?' failed':'');
    const lines=Array.isArray(s.logs)?s.logs:[];
    const text=lines.length?lines.join('\n'):(s.current||'No runs yet in this session.');
    if(v.miniLog.textContent!==text){v.miniLog.textContent=text;v.miniLog.scrollTop=v.miniLog.scrollHeight;}
   }
   async function refreshTasks(){
    try{
     const list=await api('tasks','GET',undefined,true);
     for(const tk of list)updateTaskView(tk);
    }catch{}
   }
   await refreshTasks();
   setInterval(refreshTasks,1500);
  }
  if(tab==='status'){
   const about=el('div',undefined,'panel');
   about.append(el('h2','About Playarr'),el('p',`Data folder: ${c.data_dir} · Public URL: ${c.public_url||'Not set'} · Auto-scan: ${c.scan.interval_minutes?`Every ${c.scan.interval_minutes} min`:'Manual only'}`,'muted'));
   content.append(about);
   const histPanel=el('div',undefined,'panel');histPanel.append(el('h2','Recent Downloads (History)'));
   const histPre=el('pre',undefined,'server-log');histPre.style.maxHeight='180px';
   api('history').then(items=>{histPre.textContent=items.length?items.slice(0,50).map(i=>`${i.time}  ${i.ip}  ${i.path}`).join('\n'):'No downloads recorded yet.';}).catch(()=>{});
   histPanel.append(histPre);content.append(histPanel);
   const bkPanel=el('div',undefined,'panel');bkPanel.append(el('h2','Config & Metadata Backups'));
   const bkList=el('pre',undefined,'server-log');bkList.style.maxHeight='140px';
   async function loadBks(){try{const bks=await api('backups');bkList.textContent=bks.length?bks.map(b=>`${b.time}  ${b.name} (${formatSize(b.size)})`).join('\n'):'No backups created yet.';}catch{}}
   bkPanel.append(button('Create Backup Now',async()=>{const r=await api('backups','POST',{});notify('Backup created: '+r.name);await loadBks();},'primary'),bkList);
   loadBks();content.append(bkPanel);
  }
  async function refresh(){if(refreshing)return;refreshing=true;try{const b=await api('status','GET',undefined,true);scan.update(b.scan,b.packages);stats.replaceChildren();for(const [n,label]of [[b.packages,'available packages'],[b.scan.inspected,'read this scan'],[b.scan.reused,'reused from cache'],[b.scan.errors.length,'warnings']]){const stat=el('div',undefined,'stat');stat.append(el('strong',n||0),el('span',label));stats.append(stat)}if(b.restart_required)notify('Settings saved. Restart the server to apply network or data-folder changes.')}catch(e){notify(e.message,true)}finally{refreshing=false}}
  await refresh();setInterval(refresh,2000);return;
 }

 const panel=el('div',undefined,'panel');
 let getGeneral=()=>({}),getAdmin=()=>c.admin,getScan=()=>c.scan,getMappings=()=>c.mappings,getIGDB=()=>c.igdb,getUsers=()=>c.users||{enabled:false,allow_registration:false},saveUI=()=>{};
 if(tab==='folders'){
  panel.append(el('h2','Package Folders'));
  getMappings=mappingEditor(panel,c);
 }else if(tab==='scanning'){
  panel.append(el('h2','Automatic Scanning'));
  getScan=scanFields(panel,c);
 }else if(tab==='metadata'){
  panel.append(el('h2','IGDB Metadata'));
  getIGDB=igdbFields(panel,c);
  const overrides=el('details',undefined,'panel');overrides.open=true;
  overrides.append(el('summary','Metadata Overrides (by Title ID)'),el('p','A JSON object keyed by Title ID. Example: {"CUSA12345":{"summary":"My description"}}. Run a scan after saving.','muted'));
  const text=area(overrides,'Overrides JSON',JSON.stringify(await api('metadata/overrides'),null,2));
  overrides.append(button('Save overrides',async()=>{let parsed;try{parsed=JSON.parse(text.value)}catch{throw Error('Overrides must be valid JSON. Check commas, quotes and braces.')}const b=await api('metadata/overrides','PUT',parsed);notify(b.status)}));
  content.append(overrides);
 }else{
  panel.append(el('h2','Host & Network'));
  getGeneral=generalFields(panel,c);
  const secPanel=el('div',undefined,'panel');secPanel.append(el('h2','Security'));getAdmin=securityFields(secPanel,c);content.append(secPanel);
  const uiPanel=el('div',undefined,'panel');uiPanel.append(el('h2','UI Settings'));saveUI=uiSettingsFields(uiPanel);content.append(uiPanel);
  const usersPanel=el('div',undefined,'panel');usersPanel.append(el('h2','Users, Google Sign-In & Console Pairing'));
  const uCfg=c.users||{enabled:false,allow_registration:false};
  const uEn=field(usersPanel,'Enable Multi-User System (consoles, /activate, cloud saves)',Boolean(uCfg.enabled),'checkbox');
  const uReg=field(usersPanel,'Allow local email/password registration',Boolean(uCfg.allow_registration),'checkbox');
  const uTimeout=field(usersPanel,'Login session timeout (minutes)',uCfg.session_timeout_minutes||720,'number','Default 720 (12 hours). Range: 5–43200. Expired sessions are redirected to /login.');
  const gCID=field(usersPanel,'Google OAuth Client ID',uCfg.google_client_id||'','text','From Google Cloud Console → Credentials → OAuth 2.0 Client ID.');
  const gCSec=field(usersPanel,'Google OAuth Client Secret','','password',session.google_secret_set?'Saved on server. Leave blank to keep existing secret.':'Paste Client Secret from Google Cloud Console.');
  const defaultCB=(c.public_url||'').replace(/\/$/,'')+'/api/v1/auth/google/callback';
  const gRedir=field(usersPanel,'Google Authorized Redirect URI',uCfg.google_redirect_url||defaultCB,'url','Must match Google Cloud Console exactly.');
  const gHelp=el('details');
  gHelp.append(el('summary','Google OAuth setup instructions'));
  gHelp.append(el('pre',`1. Open https://console.cloud.google.com/apis/credentials\n2. Create / select a project and configure OAuth Consent Screen (External or Internal).\n3. Click "Create Credentials" → "OAuth client ID" → Application type: "Web application".\n4. Under "Authorized redirect URIs", add:\n   ${defaultCB}\n5. Copy Client ID and Client Secret into the fields above (or env vars PS4_GOOGLE_CLIENT_ID / PS4_GOOGLE_CLIENT_SECRET).\n6. Save Settings below, then users can click "Continue with Google" on /login and link consoles at /activate.`));
  usersPanel.append(gHelp);
  const uListWrap=el('div');uListWrap.style.marginTop='14px';
  api('users').then(users=>{
   if(!users.length){uListWrap.append(el('p','No user accounts registered yet.','muted'));return;}
   const ut=el('table',undefined,'sonarr-table');ut.innerHTML='<thead><tr><th>User</th><th>Provider</th><th>Consoles</th><th>Action</th></tr></thead>';
   const ub=el('tbody');
   for(const u of users){
    const ur=el('tr');
    const ua=el('td');ua.append(button('Delete',async()=>{if(!confirm(`Delete user ${u.email}?`))return;await api('users?id='+encodeURIComponent(u.id),'DELETE');ur.remove();notify('User deleted.');},'icon-btn'));
    ur.append(el('td',`${u.name} (${u.email})`),el('td',u.provider),el('td',String(u.consoles||0)),ua);ub.append(ur);
   }
   ut.append(ub);uListWrap.append(ut);
  }).catch(()=>{});
  usersPanel.append(uListWrap);
  getUsers=()=>({enabled:uEn.checked,allow_registration:uReg.checked,session_timeout_minutes:Math.max(5,Math.min(43200,Number(uTimeout.value)||720)),google_client_id:gCID.value.trim(),google_client_secret:gCSec.value.trim(),google_redirect_url:gRedir.value.trim()});
  content.append(usersPanel);
  const whPanel=el('div',undefined,'panel');whPanel.append(el('h2','Webhooks'));
  api('webhooks').then(wh=>{
   const whEn=field(whPanel,'Enable Webhook notifications',Boolean(wh.enabled),'checkbox');
   const whUrl=field(whPanel,'Webhook URL (Discord/HTTP POST)',wh.url||'','url','Receives JSON event payloads.');
   const whRow=el('div',undefined,'row');
   whRow.append(
    button('Save Webhook',async()=>{await api('webhooks','PUT',{enabled:whEn.checked,url:whUrl.value.trim()});notify('Webhook saved.');},'primary'),
    button('Test Webhook',async()=>{await api('webhooks/test','POST',{});notify('Test webhook sent.');})
   );
   whPanel.append(whRow);
  }).catch(()=>{});
  content.append(whPanel);
  const emPanel=el('div',undefined,'panel');emPanel.append(el('h2','Email Notifications (Gmail OAuth2 / SMTP)'));
  const eqs=new URLSearchParams(location.search);
  if(eqs.get('email')==='connected')notify('Gmail account connected successfully for sending emails!');
  if(eqs.has('email_err'))notify('Gmail connection failed: '+eqs.get('email_err'),true);
  api('email').then(em=>{
   const emEn=field(emPanel,'Enable Email Notifications',Boolean(em.enabled),'checkbox');
   const modeLbl=el('label','Sending method');const modeSel=el('select');
   for(const [v,lbl] of [['gmail_oauth','Gmail OAuth2 (Connect any Google account)'],['smtp','SMTP / Gmail App Password']]){const o=el('option',lbl);o.value=v;if(em.mode===v)o.selected=true;modeSel.append(o)}
   modeLbl.append(modeSel);emPanel.append(modeLbl);

   const gBox=el('div');gBox.style.margin='12px 0';
   const gStatus=el('p',em.gmail_connected?`Connected sender: ${em.sender_email||'Gmail account'}`:'No Gmail account connected yet.',em.gmail_connected?'success':'muted');
   const gBtns=el('div',undefined,'row-actions');
   const connBtn=el('a','G  Connect Gmail Account','google-btn');connBtn.style.width='auto';connBtn.href='/api/v1/email/google/start';
   if(!em.google_oauth_ready){connBtn.style.opacity='0.5';connBtn.onclick=e=>{e.preventDefault();notify('Save Google Client ID and Client Secret in Users settings above first.',true)}}
   gBtns.append(connBtn);
   if(em.gmail_connected){
    gBtns.append(button('Disconnect',async()=>{await api('email/google/disconnect','POST',{});notify('Gmail account disconnected.');location.reload()},'icon-btn'));
   }
   const gGuide=el('details');gGuide.append(el('summary','Gmail API OAuth setup instructions'));
   gGuide.append(el('pre',`1. In Google Cloud Console, enable "Gmail API" (APIs & Services → Library).\n2. In your OAuth 2.0 Client ID, add this Authorized Redirect URI:\n   ${em.google_redirect_url||''}\n3. Add the sender Gmail account under OAuth Consent Screen → Test users (or publish app to Production so refresh token does not expire after 7 days).\n4. Click "Connect Gmail Account" above and select ANY Gmail account you want Playarr to send from.`));
   gBox.append(gStatus,gBtns,gGuide);

   const sBox=el('div');sBox.style.margin='12px 0';
   const sHost=field(sBox,'SMTP Host',em.smtp_host||'smtp.gmail.com','text');
   const sPort=field(sBox,'SMTP Port',em.smtp_port||587,'number');
   const sUser=field(sBox,'SMTP Username / Gmail',em.smtp_user||'','text');
   const sPass=field(sBox,'SMTP Password / App Password','','password',em.smtp_password_set?'Saved on server. Leave blank to keep existing.':'Use a 16-char Google App Password.');
   const syncMode=()=>{gBox.hidden=modeSel.value!=='gmail_oauth';sBox.hidden=modeSel.value!=='smtp'};
   modeSel.onchange=syncMode;syncMode();

   const emName=field(emPanel,'Sender display name (e.g. Playarr Server)',em.sender_name||'Playarr Server','text','Appears as: Display Name <your-gmail@gmail.com>');
   const emTo=field(emPanel,'Extra admin recipient email(s) (optional, comma-separated)',em.admin_recipients||'','text','Combined with Administrator email from Security settings above. Leave blank to send only to the Administrator email.');
   const digestHr=field(emPanel,'Digest send hour (UTC, 0–23)',em.digest_hour_utc??20,'number','Daily digest runs once/day; Weekly digest runs every Saturday at this hour.');
   const evRow=el('div',undefined,'row');
   const evPair=field(evRow,'Console paired',Boolean(em.notify_console_paired),'checkbox');
   const evSave=field(evRow,'Save backup uploaded',Boolean(em.notify_save_backup),'checkbox');
   const evUser=field(evRow,'New user registered',Boolean(em.notify_new_user),'checkbox');
   const evErr=field(evRow,'System / client errors',Boolean(em.notify_errors),'checkbox');
   const evDaily=field(evRow,'Daily digest',Boolean(em.notify_daily_digest),'checkbox');
   const evWeekly=field(evRow,'Weekly digest (Saturday)',Boolean(em.notify_weekly_digest),'checkbox');
   const evCountry=field(evRow,'New country connected',Boolean(em.notify_new_country),'checkbox');
   const evAnonDl=field(evRow,'Anonymous package download',Boolean(em.notify_anon_download),'checkbox');
   const trafLim=field(emPanel,'Daily traffic alert threshold (GB, 0 = disabled)',em.daily_traffic_alert_gb??0,'number','Sends one admin email per day when UTC download traffic exceeds this limit.');
   const tplRow=el('div',undefined,'row');tplRow.style.marginTop='12px';
   const tplLbl=el('label','Test / Preview template');const tplSel=el('select');
   for(const [v,lbl] of [['activation','Account Activation (with code & link)'],['daily_digest','Daily Digest (with charts)'],['weekly_digest','Weekly Digest — Saturday (with 7-day chart)'],['new_user','New User Registered'],['console_paired','Console Activated (with summary)'],['error_alert','System / Client Error Alert'],['test','Simple Test Email']]){
    const o=el('option',lbl);o.value=v;tplSel.append(o);
   }
   tplLbl.append(tplSel);
   const emActs=el('div',undefined,'row');emActs.style.marginTop='10px';
   emActs.append(
    button('Save Email Settings',async()=>{
     await api('email','PUT',{enabled:emEn.checked,mode:modeSel.value,sender_name:emName.value.trim(),sender_email:sUser.value.trim(),admin_recipients:emTo.value.trim(),smtp_host:sHost.value.trim(),smtp_port:Number(sPort.value)||587,smtp_user:sUser.value.trim(),smtp_password:sPass.value,notify_console_paired:evPair.checked,notify_save_backup:evSave.checked,notify_new_user:evUser.checked,notify_errors:evErr.checked,notify_daily_digest:evDaily.checked,notify_weekly_digest:evWeekly.checked,notify_new_country:evCountry.checked,notify_anon_download:evAnonDl.checked,daily_traffic_alert_gb:Math.max(0,Number(trafLim.value)||0),digest_hour_utc:Math.max(0,Math.min(23,Number(digestHr.value)||20))});
     notify('Email notification settings saved.');
    },'primary'),
    button('Preview Design',async()=>{
     const prev=await api('email/preview?template='+encodeURIComponent(tplSel.value));
     const d=el('dialog',undefined,'hero-dialog inspect-dialog');
     const dh=el('div',undefined,'inspect-head');
     dh.append(el('h3',prev.subject||'Email Preview'),button('✕',()=>d.close(),'icon-btn'));
     const frame=document.createElement('iframe');
     frame.setAttribute('sandbox','');
     frame.style.width='100%';frame.style.height='680px';frame.style.border='0';frame.style.background='#0a101d';
     frame.srcdoc=prev.html||'';
     d.append(dh,frame);
     d.onclick=e=>{if(e.target===d)d.close()};d.onclose=()=>d.remove();
     document.body.append(d);d.showModal();
    }),
    button('Send Test Email',async()=>{
     const to=prompt('Send test email to:',emTo.value.trim()||em.sender_email||'');
     if(to===null)return;
     const res=await api('email/test','POST',{to:to.trim(),template:tplSel.value});
     notify(`Test email (${tplSel.value}) sent to ${res.to}!`);
    })
   );
   tplRow.append(tplLbl);
   emPanel.append(gBox,sBox,emName,emTo,digestHr,trafLim,evRow,tplRow,emActs);
  }).catch(()=>{});
  content.append(emPanel);
 }
 const saveBar=el('div',undefined,'settings-toolbar');
 saveBar.append(el('span','Changes apply to this settings page.','settings-toolbar-info'));
 saveBar.append(button('💾 '+t('settings.save','Save Changes'),async()=>{
  saveUI();
  await loadLang();
  const next={...c,...getGeneral(),admin:getAdmin(),scan:getScan(),mappings:getMappings(),igdb:getIGDB(),users:getUsers()};
  if(tab==='general'){
   try{
    const b=await api('settings','PUT',next);
    notify(b.restart_required?'Saved. Restart the server to apply network or data-folder changes.':'Saved. Changes applied.');
    if(b.login_required)location.href='/login';
   }catch(e){
    notify('UI settings saved locally. Server settings error: '+e.message,true);
   }
   return;
  }
  const b=await api('settings','PUT',next);
  notify(b.restart_required?'Saved. Restart the server to apply network or data-folder changes.':'Saved. Changes applied.');
  if(b.login_required)location.href='/login';
 },'primary'));
 content.prepend(panel);
 content.prepend(saveBar);
}
document.querySelector('#logout').onclick=async()=>{try{await api('auth/logout','POST',{});location.href='/login'}catch(e){notify(e.message,true)}};
async function refreshPresence(){
 try{
  const r=await fetch('/api/v1/presence',{credentials:'same-origin'});
  if(!r.ok)return;
  const d=await r.json();
  const total=d.online_total||0,web=d.online_web||0,ps4=d.online_ps4||0,ips=d.online_ips||0;
  const parts=[];
  if(web>0)parts.push(`${web} web`);
  if(ps4>0)parts.push(`${ps4} PS4`);
  const txt=total>0?`${total} online (${parts.join(' · ')})`:'0 online';
  const tip=`Active in the last 5 minutes · ${web} web · ${ps4} PS4 · ${ips} unique IP(s)`;
  for(const prefix of ['footer','sidebar']){
   const wrap=document.getElementById(prefix+'-online');
   const dot=document.getElementById(prefix+'-online-dot');
   const lbl=document.getElementById(prefix+'-online-text');
   if(wrap)wrap.title=tip;
   if(dot)dot.className='status-dot '+(total>0?'online':'offline');
   if(lbl)lbl.textContent=txt;
  }
 }catch{}
}
refreshPresence();
setInterval(refreshPresence,30000);
const pageLoading=el('div',undefined,'page-loading'),pageLoadingBar=el('progress');pageLoadingBar.setAttribute('aria-label','Loading page data');pageLoading.append(pageLoadingBar,el('p','Loading data from your server…'),el('small','This may take a moment on a NAS. The page will update when it is ready.'));content.append(pageLoading);
(async()=>{await loadLang();await loadTaxonomy();try{if(location.pathname==='/setup'){document.body.classList.add('auth-screen');await setup()}else if(location.pathname==='/login')await login();else if(location.pathname==='/guide'&&typeof window.playarrGuidePage==='function')await window.playarrGuidePage();else if(location.pathname==='/contact')await contactPage();else if(location.pathname==='/recovery')await recoveryPage();else if(location.pathname==='/confirm-code')await confirmCodePage();else if(location.pathname==='/verify')await verifyPage();else if(location.pathname==='/activate'){try{await activatePage()}catch(e){if(e.message.includes('login required')||e.message.includes('sign in'))location.href='/login?next=/activate';else throw e}}else if(location.pathname==='/consoles'){try{await consolesPage()}catch(e){if(e.message.includes('login required')||e.message.includes('sign in'))location.href='/login?next=/consoles';else throw e}}else if(location.pathname==='/saves'){try{await savesPage()}catch(e){if(e.message.includes('login required')||e.message.includes('sign in'))location.href='/login?next=/saves';else throw e}}else if(location.pathname==='/admin'){try{await admin()}catch(e){if(e.message.includes('login required')||e.message.includes('sign in'))location.href='/login';else throw e}}else await library()}catch(e){notify(e.message,true)}finally{pageLoading.remove()}})();
