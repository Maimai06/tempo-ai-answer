import {readFile} from 'node:fs/promises';
import vm from 'node:vm';
import assert from 'node:assert/strict';

const source=await readFile(process.argv[2]||new URL('../selector.html',import.meta.url),'utf8');
const script=source.match(/<script>([\s\S]*?)<\/script>/)[1];
const core=script.slice(0,script.indexOf('el("course-search").addEventListener'));
let document;
class Node{
 constructor(tag='div'){this.tagName=tag.toUpperCase();this.children=[];this.dataset={};this.listeners=new Map();this.style={};this.value='';this.className='';this.scrollTop=0;this.scrollLeft=0;this.disabled=false;this.checked=false;this.textContent='';this.attributes=new Map();}
 append(...nodes){for(let node of nodes){if(node?.tagName==='#FRAGMENT'){this.append(...node.children);continue}if(typeof node==='string')node={textContent:node};node.parentElement=this;this.children.push(node)}}
 replaceChildren(...nodes){if(this.contains(document.activeElement))document.activeElement=null;this.children=[];this.scrollTop=0;this.append(...nodes)}
 contains(node){return !!node&&(node===this||this.children.some(child=>child.contains?.(node)))}
 setAttribute(k,v){this.attributes.set(k,String(v))}
 getAttribute(k){return this.attributes.get(k)}
 addEventListener(type,fn){if(!this.listeners.has(type))this.listeners.set(type,[]);this.listeners.get(type).push(fn)}
 dispatchEvent(event){event.target??=this;for(const fn of this.listeners.get(event.type)||[])fn(event);return true}
 focus(){document.activeElement=this}
 matches(selector){
  if(selector==='[data-scroll-key]')return this.dataset.scrollKey!==undefined;
  if(selector==='[data-focus-key]')return this.dataset.focusKey!==undefined;
  if(selector==='input[data-course-id]')return this.tagName==='INPUT'&&this.dataset.courseId!==undefined;
  if(selector==='input[data-step-id]')return this.tagName==='INPUT'&&this.dataset.stepId!==undefined;
  if(selector==='input')return this.tagName==='INPUT';
  if(selector==='.course-open')return this.className.split(' ').includes('course-open');
  if(selector==='.course-choice-row')return this.className.split(' ').includes('course-choice-row');
  if(selector==='label.choice-row')return this.tagName==='LABEL'&&this.className.split(' ').includes('choice-row');
  if(selector==='.step-list')return this.className==='step-list';
  return false;
 }
 querySelectorAll(selector){const out=[];for(const child of this.children){if(child.matches?.(selector))out.push(child);out.push(...(child.querySelectorAll?.(selector)||[]))}return out}
 querySelector(selector){return this.querySelectorAll(selector)[0]||null}
 getBoundingClientRect(){let list=this;while(list.parentElement&&!['courses','selected-courses'].includes(list.id))list=list.parentElement;if(list===this)return {top:0,bottom:240,width:400,height:240};const anchors=list.querySelectorAll('[data-scroll-key]');const index=anchors.indexOf(this);const top=Math.max(0,index)*42-list.scrollTop;return {top,bottom:top+42,width:400,height:42}}
}
const elements=new Map();let currentMode='formal';let requests=[];let fetchHook;
document={activeElement:null,createElement:tag=>new Node(tag),createDocumentFragment:()=>new Node('#fragment'),createTextNode:text=>({textContent:text}),getElementById:id=>{if(!elements.has(id)){const node=new Node();node.id=id;elements.set(id,node)}return elements.get(id)},querySelector:selector=>selector.startsWith('meta')?{content:'fixture-key'}:selector.includes('name="mode"')?{value:currentMode}:null};
const context=vm.createContext({document,Event:class{constructor(type,options={}){this.type=type;Object.assign(this,options)}},fetch:async(path,options)=>{requests.push({path,method:options?.method||'GET'});if(fetchHook)return fetchHook(path,options);const id=new URL(path,'http://fixture').searchParams.get('course_id');return {ok:true,status:200,json:async()=>steps(id)}}});
vm.runInContext(core,context);const run=code=>vm.runInContext(code,context);
const steps=id=>[{id:id+'-done',name:'已完成',sequence:1,finished:true},{id:id+'-todo',name:'未完成',sequence:2,finished:false}];
function reset(count=27){currentMode='formal';requests=[];fetchHook=null;elements.clear();document.activeElement=null;run(`data.classroomId='class';data.classroomEpoch++;data.courses=Array.from({length:${count}},(_,i)=>({id:'c'+(i+1),number:'1-'+(i+1),name:'实验'+(i+1),chapter:'章'}));data.steps.clear();data.selectedSteps.clear();data.pendingSelectAll.clear();data.loadingCourses.clear();data.courseErrors.clear();data.courseEpoch.clear();data.bulkSerial++;data.bulkSelecting=false;data.busy=0;data.started=false;data.activeCourseId='';renderCourses();renderSelected();updateSummary();`)}

reset();run(`data.steps.set('c24',${JSON.stringify(steps('c24'))});data.activeCourseId='c24';renderCourses();`);
const courses=document.getElementById('courses');courses.scrollTop=840;
let input=courses.querySelectorAll('input[data-course-id]').find(n=>n.dataset.courseId==='c24');input.focus();input.checked=true;input.dispatchEvent(new context.Event('change'));
assert.equal(courses.scrollTop,840,'selecting an experiment reset the course list to 1-1');
assert.equal(document.activeElement?.dataset.focusKey,'course-check-c24','keyboard focus was lost');
const selected=document.getElementById('selected-courses');selected.scrollTop=90;run('renderSelected()');assert.equal(selected.scrollTop,90,'selected-step list lost its position');
await run(`loadCourseSteps('c25')`);assert.equal(courses.scrollTop,840,'async loading reset course scroll');
console.log('PASS scroll and focus survive selection and async rendering');

reset(2);let release;
fetchHook=async()=>new Promise(resolve=>{release=()=>resolve({ok:true,status:200,json:async()=>steps('c1')})});
const first=run(`loadCourseSteps('c1',{selectAll:true})`);
run(`data.steps.set('c2',${JSON.stringify(steps('c2'))});data.activeCourseId='c2';renderCourses();renderSelected();`);release();await first;
assert.equal(run('data.activeCourseId'),'c2','old response stole the current experiment');
console.log('PASS delayed response does not switch the active experiment');

reset();run(`data.activeCourseId='c24'`);document.getElementById('courses').scrollTop=840;
await run('selectAllCourses()');assert.equal(run('effectiveSelection().steps'),27);assert.equal(run('effectiveSelection().passed'),0);assert.equal(requests.length,27);assert.ok(requests.every(r=>r.method==='GET'&&r.path.startsWith('/api/select/steps?')),'select-all started answering or grading');assert.equal(run('data.activeCourseId'),'c24');assert.equal(document.getElementById('courses').scrollTop,840);assert.equal(document.getElementById('start').disabled,false);
console.log('PASS select-all only chooses unfinished steps and preserves current view');

reset(3);document.getElementById('course-search').value='实验2';run('renderCourses();updateSummary()');await run('selectAllCourses()');assert.equal(run('effectiveSelection().steps'),1);assert.equal(requests.length,1);assert.ok(requests[0].path.includes('course_id=c2'));
console.log('PASS filtered select-all uses only the displayed experiment range');

reset(3);fetchHook=async()=>new Promise(resolve=>{release=()=>resolve({ok:true,status:200,json:async()=>steps('c1')})});const pending=run('selectAllCourses()');assert.equal(document.getElementById('start').disabled,true);run('clearAllSelection()');release();await pending;assert.equal(run('effectiveSelection().steps'),0);assert.equal(requests.length,1);assert.equal(run('data.bulkSelecting'),false);assert.equal(run('data.pendingSelectAll.size'),0);
console.log('PASS clear selection cancels bulk loading and prevents late reselection');

reset(2);currentMode='trial';run('updateSummary()');await run('selectAllCourses()');assert.equal(requests.length,0);assert.equal(document.getElementById('select-all-courses').disabled,true);
console.log('PASS single-step trial blocks bulk selection');

reset(3);fetchHook=async path=>{const id=new URL(path,'http://fixture').searchParams.get('course_id');return id==='c2'?{ok:false,status:500,text:async()=> 'fixture load failure'}:{ok:true,status:200,json:async()=>steps(id)}};await run('selectAllCourses()');assert.equal(run('effectiveSelection().steps'),2);assert.equal(run('data.courseErrors.size'),1);assert.equal(run('data.bulkSelecting'),false);assert.ok(document.getElementById('message').textContent.includes('1 个实验读取失败'));
console.log('PASS partial bulk-load errors remain visible without discarding successful selections');
