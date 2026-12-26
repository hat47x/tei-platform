// Runs the generated screen script unchanged with a small DOM stand-in and
// reports, for one save answer and one lookup answer, when the screen offers to
// give the attempt up. It is not a browser.
const fs = require("fs"), vm = require("vm"), {webcrypto} = require("crypto");
class El{constructor(t,c){this.tag=t;this.className=c||'';this.a={};this.kids=[];this._t='';this.disabled=false;this.dataset={}}
 setAttribute(k,v){this.a[k]=String(v)} getAttribute(k){return k in this.a?this.a[k]:null} hasAttribute(k){return k in this.a} removeAttribute(k){delete this.a[k]}
 appendChild(e){e.parent=this;this.kids.push(e)} remove(){this.parent.kids=this.parent.kids.filter(x=>x!==this)}
 get textContent(){return this._t+this.kids.map(k=>k.textContent).join(' ')} set textContent(v){this._t=v;this.kids=[]}
 querySelectorAll(s){const o=[];for(const k of this.kids){if(s[0]==='.'&&k.className===s.slice(1))o.push(k);o.push(...k.querySelectorAll(s))}return o}
 querySelector(s){for(const k of this.kids){if((s[0]==='.'&&k.className===s.slice(1))||(s==='button[type="submit"]'&&k.tag==='button'&&k.type==='submit'))return k;const r=k.querySelector(s);if(r)return r}return null}}
let local={},acks=[];
var mk=function(rev,body,writer='w'){const f=new El('form','operation');f.a={'data-operation-id':'app.update.d','data-target-key':'k1',action:'/op','data-body':JSON.stringify(body),'data-recovery':writer+'@'+rev,'data-recovery-writer':writer,'data-recovery-row':'a'.repeat(64)};
 const b=new El('button');b.type='submit';f.appendChild(b);f.appendChild(new El('div','operation-answer'));return f}
function world(file,store,forms,reply,inputs,page){const calls=[];const c=vm.createContext({console,crypto:webcrypto,Uint8Array,JSON,Array,Object,
 sessionStorage:{getItem:k=>k in store?store[k]:null,setItem:(k,v)=>{store[k]=v},removeItem:k=>{delete store[k]}},
 localStorage:{get length(){return Object.keys(local).length},key:i=>Object.keys(local)[i],getItem:k=>k in local?local[k]:null,setItem:(k,v)=>{local[k]=v},removeItem:k=>{delete local[k]}},
 document:{createElement:t=>new El(t),createTextNode:t=>{const n=new El('#text');n._t=t;return n},querySelectorAll:s=>s.includes('data-recovery')?forms:[],querySelector:()=>null},
 window:{location:{href:'/',reload(){calls.push(['reload'])}}},DOMParser:class{parseFromString(){return{querySelector:()=>page&&page()}}},FormData:class{forEach(f){for(const k in inputs)f(inputs[k],k)}},
 fetch:async(u,o)=>{if(o.body&&JSON.parse(o.body).acknowledge===true){acks.push(u);return{status:200,json:async()=>({status:'acknowledged'}),headers:{get:()=>o.headers['X-Tei-Attempt']}}}calls.push([u,o.method]);if(o.method==='GET'){if(!page)throw new Error('x');return{ok:true,status:200,text:async()=>'<p>'}}const [st,body]=reply(u);return{ok:st>=200&&st<300,status:st,text:async()=>body,json:async()=>JSON.parse(body),headers:{get:()=>o.headers['X-Tei-Attempt']}}}});
 vm.runInContext(fs.readFileSync(file,'utf8'),c);return{c,calls}}


const tick = () => new Promise(r => setTimeout(r, 5));
(async () => {
  const [, , file, input] = process.argv, out = [];
  for (const c of JSON.parse(fs.readFileSync(input, "utf8"))) {
    local = {}; acks = [];
    const store = {}, kept = () => Object.keys(store).length !== 0, reply = a => [a.status, JSON.stringify(a.body)];
    const first = mk("r1", c.body), w = world(file, store, [], () => reply(c.save), c.inputs || {}, () => first);
    if (c.late) { w.c.screenOperationState.appliedSeq.k1 = 99; }
    w.c.screenOperationSubmit({preventDefault() {}}, first); await tick();
    const got = {name: c.name, keptAfterSave: kept(), hintAfterSave: Object.keys(local).length !== 0, releaseBeforeLookup: !!first.querySelector(".operation-release")};
    if (c.lookup && kept()) {
      const again = mk("r1", c.body), w2 = world(file, store, [again], () => reply(c.lookup), {}, () => again);
      got.releaseBeforeLookup = got.releaseBeforeLookup || !!again.querySelector(".operation-release");
      if (c.cleared) { for (const k of Object.keys(store)) { delete store[k]; } }
      again.querySelector(".operation-lookup").onclick(); await tick();
      const release = again.querySelector(".operation-release");
      got.releaseAfterLookup = !!release; got.keptAfterLookup = kept();
      if (release) { release.onclick(); await tick(); got.keptAfterRelease = kept(); if (Object.keys(local).length) { throw Error(c.name + ": the released attempt still blocks the row"); } }
      got.calls = w2.calls.map(call => call.join(" "));
    }
    if (c.regenerated) {
      const next = mk("r2", c.body, c.writer), w3 = world(file, store, [next], () => { throw Error("sent"); }, {}, () => next);
      await tick();
      got.keptAfterLookup = kept(); got.calls = w3.calls.map(call => call.join(" "));
      got.buttons = ["lookup", "release"].filter(name => next.querySelector(".operation-" + name));
      got.next = next.querySelector(".operation-result-next").textContent;
      got.submit = !next.querySelector('button[type="submit"]').disabled;
    }
    got.acks = acks.join(" ");
    out.push(got);
  }
  process.stdout.write(JSON.stringify(out));
})();
