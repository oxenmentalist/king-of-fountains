(() => {
  'use strict';
  if (globalThis.KOF) return;
  const $ = id => document.getElementById(id);
  const reader = $('reader');
  const state = {requested:0, revision:0, path:'', source:'', issues:[], selected:-1, explicitZoom:null, zoom:1, query:'', matches:[], match:-1, fontReady:false, inspectorMode:'issues', outline:[], scenes:[], collapsed:new Set(), activeScene:null, followNeovim:true, followLine:0, followedKey:null};
  const layoutProgress={stage:'idle'};
  const MAX_PAGES=5000, MAX_FRAGMENTS=100000, PAGE_HEIGHT=864;
  const post = message => {try {window.webkit.messageHandlers.kof.postMessage(message);} catch (_) {}};
  const tick = () => new Promise(resolve => setTimeout(resolve,0));
  const textNodes = element => {const nodes=[];const walker=document.createTreeWalker(element,NodeFilter.SHOW_TEXT);while(walker.nextNode())nodes.push(walker.currentNode);return nodes;};
  const point = (nodes, offset) => {for (const node of nodes) {if(offset<=node.length)return [node,offset];offset-=node.length;} const last=nodes[nodes.length-1];return last?[last,last.length]:null;};
  const identity = (block,nodes) => {const peers=nodes.filter(n=>n.dataset.fingerprint===block.dataset.fingerprint);const ids=[...new Set(peers.map(n=>n.dataset.id))];return {fingerprint:block.dataset.fingerprint,occurrence:ids.indexOf(block.dataset.id)};};
  const corresponding = (location,nodes) => {if(!location)return [];const peers=nodes.filter(n=>n.dataset.fingerprint===location.fingerprint);const ids=[...new Set(peers.map(n=>n.dataset.id))];const id=ids[Math.min(location.occurrence||0,Math.max(0,ids.length-1))];return peers.filter(n=>n.dataset.id===id);};
  const hash = value => {let h=2166136261;for(let i=0;i<value.length;i++){h^=value.charCodeAt(i);h=Math.imul(h,16777619);}return (h>>>0).toString(16);};
  const status = message => {const text=String(message||'');const routine=!text||text==='Watching'||text==='Updating';$('status-text').textContent=routine?'':text;$('status').hidden=routine;};
  const reportLayout = (name='layout') => post({name,revision:state.revision,pages:document.querySelectorAll('#pages .page').length,issues:state.issues.length,zoom:Math.round(state.zoom*100),outlineVisible:!$('outline').hidden,followNeovim:state.followNeovim});
  function capture() {
    const nodes=[...document.querySelectorAll('#pages [data-fingerprint]')];
    const top=reader.getBoundingClientRect().top;
    let index=nodes.findIndex(node=>node.getBoundingClientRect().bottom>top);
    if(index<0)index=nodes.length-1;
    const node=nodes[index], rect=node?.getBoundingClientRect();
    const selection=window.getSelection();let selected=null;
    if(selection && !selection.isCollapsed && reader.contains(selection.anchorNode) && reader.contains(selection.focusNode)) {
      const endpoint=(target,offset)=>{const parent=target.nodeType===1?target:target.parentElement;let block=parent?.closest('[data-fingerprint]');if(!block){const range=document.createRange();range.selectNodeContents($('pages'));try{range.setEnd(target,offset);}catch(_){return null;}const mapped=point(textNodes($('pages')),range.toString().length);if(!mapped)return null;target=mapped[0];offset=mapped[1];block=target.parentElement?.closest('[data-fingerprint]');if(!block)return null;}const range=document.createRange();range.selectNodeContents(block);try{range.setEnd(target,offset);}catch(_){return null;}return {...identity(block,nodes),offset:Number(block.dataset.fragment||0)+range.toString().length};};
      selected={anchor:endpoint(selection.anchorNode,selection.anchorOffset),focus:endpoint(selection.focusNode,selection.focusOffset)};
    }
    const active=document.activeElement;const outlineIndex=active?.hasAttribute('data-outline-index')?Number(active.dataset.outlineIndex):-1;const outlineFocus=outlineIndex>=0?{key:state.outline[outlineIndex]?.key,index:outlineIndex}:null;const issueFocus=active?.classList.contains('issue-row');const activeIssue=state.issues[state.selected];const match=state.matches[state.match],matchFingerprint=match?.closest('[data-fingerprint]')?.dataset.fingerprint;const find=match?{fingerprint:matchFingerprint,occurrence:state.matches.slice(0,state.match).filter(m=>m.closest('[data-fingerprint]')?.dataset.fingerprint===matchFingerprint).length,index:state.match}:null;
    return {outlineFocus,issueFocus,issue:activeIssue?{code:activeIssue.code,marked:activeIssue.marked,message:activeIssue.message}:null,find,...(node?identity(node,nodes):{}),fragment:Number(node?.dataset.fragment||0),neighbors:[0,-1,1,-2,2,-3,3].map(delta=>nodes[index+delta]).filter(Boolean).map(n=>identity(n,nodes)),fraction:rect?(top-rect.top)/Math.max(1,rect.height):0,relative:reader.scrollTop/Math.max(1,reader.scrollHeight-reader.clientHeight),selected,focus:document.activeElement};
  }
  function restore(anchor) {
    const nodes=[...document.querySelectorAll('#pages [data-fingerprint]')];
    const candidates=corresponding(anchor,nodes);let block=candidates.find(n=>Number(n.dataset.fragment||0)===anchor.fragment)||candidates[0];
    if(!block)for(const neighbor of anchor.neighbors){block=corresponding(neighbor,nodes)[0];if(block)break;}
    if(block){const rect=block.getBoundingClientRect();reader.scrollTop+=rect.top-reader.getBoundingClientRect().top+Math.max(0,anchor.fraction)*rect.height;}
    else reader.scrollTop=anchor.relative*Math.max(0,reader.scrollHeight-reader.clientHeight);
    if(anchor.selected){const endpoint=e=>{if(!e)return null;const candidates=corresponding(e,nodes);const n=candidates.find(n=>e.offset>=Number(n.dataset.fragment||0)&&e.offset<=Number(n.dataset.fragment||0)+n.textContent.length);return n?point(textNodes(n),e.offset-Number(n.dataset.fragment||0)):null;};const a=endpoint(anchor.selected.anchor),f=endpoint(anchor.selected.focus);const sel=window.getSelection();if(a&&f){try{sel.setBaseAndExtent(...a,...f);}catch(_){sel.removeAllRanges();}}else sel.removeAllRanges();}
    if(anchor.focus && document.contains(anchor.focus) && document.activeElement!==anchor.focus)anchor.focus.focus({preventScroll:true});
    else if(anchor.outlineFocus&&!$('outline').hidden){let entry=state.outline.find(item=>item.key===anchor.outlineFocus.key)||state.outline[Math.min(anchor.outlineFocus.index,state.outline.length-1)];while(entry?.row.hidden)entry=state.outline[entry.parent];(entry?.button||$('outline-close')).focus({preventScroll:true});}
    else if(anchor.issueFocus){const buttons=$('issue-list').querySelectorAll('button');(buttons[state.selected]||$('issues-tab')).focus({preventScroll:true});}
  }
  function scale() {
    const available=Math.max(0,reader.clientWidth-48),previous=state.zoom;
    state.zoom=state.explicitZoom===null?Math.max(.5,Math.min(1,available/816)):state.explicitZoom;
    document.documentElement.style.setProperty('--scale',String(state.zoom));
    if(state.revision&&previous!==state.zoom)reportLayout('view');
  }
  async function fonts() {
    await document.fonts.ready;
    const faces=await Promise.all(['16px "Courier Prime"','bold 16px "Courier Prime"','italic 16px "Courier Prime"','bold italic 16px "Courier Prime"'].map(face=>document.fonts.load(face)));
    if(faces.some(face=>!face.length || face.some(font=>font.status!=='loaded')))throw new Error('Courier Prime could not load. Reinstall the app and retry.');
    state.fontReady=true;
  }
  function newPage(root,number,title=false) {
    if(root.children.length>=MAX_PAGES)throw new Error('This screenplay exceeds the 5,000-page layout limit.');
    const slot=document.createElement('section');slot.className='page-slot';slot.setAttribute('aria-label',title?'Title page':`Screenplay page ${number}`);
    const page=document.createElement('div');page.className='page';const body=document.createElement('div');body.className='page-body';
    if(!title&&number>1){const numeral=document.createElement('div');numeral.className='page-number';numeral.dataset.number=number;numeral.setAttribute('aria-hidden','true');page.append(numeral);}
    page.append(body);slot.append(page);root.append(slot);return body;
  }
  function splitLeaf(element,available,probe) {
    layoutProgress.stage='split-leaf';layoutProgress.available=available;layoutProgress.length=element.textContent.length;
    probe.replaceChildren(element);
    const fullHeight=element.getBoundingClientRect().height;
    if(fullHeight<=available+.5)return [element,null];
    const nodes=textNodes(element),length=nodes.reduce((n,node)=>n+node.length,0);
    if(!length || available<16)return [null,element];
    const prefixAt=offset=>{const endpoint=point(nodes,offset);const range=document.createRange();range.selectNodeContents(element);range.setEnd(...endpoint);const prefix=element.cloneNode(false);prefix.append(range.cloneContents());return prefix;};
    const fits=offset=>{const prefix=prefixAt(offset);probe.replaceChildren(prefix);return prefix.getBoundingClientRect().height<=available+.5;};
    // Prefix measurement is stable across WebKit glyph bounding-box behavior.
    // Start near the proportional estimate, keeping probes small even when a
    // single authored paragraph spans hundreds of pages.
    let lo=0,hi=Math.min(length,Math.max(1,Math.ceil(length*available/fullHeight)+128));
    while(hi<length&&fits(hi)){lo=hi;hi=Math.min(length,Math.ceil(hi*1.5)+32);}
    while(lo<hi){const mid=Math.ceil((lo+hi)/2);if(fits(mid))lo=mid;else hi=mid-1;}
    let cut=lo;
    if(cut===0)return [null,element];
    // Keep words whole at ordinary page boundaries. Long tokens retain the
    // measured character boundary as the final overflow safeguard.
    const content=element.textContent;
    if(cut<length&&!/\s/.test(content[cut-1])&&!/\s/.test(content[cut])){let word=cut;while(word>0&&!/\s/.test(content[word-1]))word--;if(word>0)cut=word;}
    layoutProgress.cut=cut;layoutProgress.lines=Math.floor(available/16);
    // Never cut a UTF-16 surrogate pair in two.
    const all=element.textContent;
    if(cut<all.length&&cut>0&&/[\uD800-\uDBFF]/.test(all[cut-1]))cut--;
    if(cut<=0)return [null,element];
    const endpoint=point(nodes,cut);const range=document.createRange();range.selectNodeContents(element);range.setEnd(...endpoint);
    const head=element.cloneNode(false);head.append(range.cloneContents());
    range.selectNodeContents(element);range.setStart(...endpoint);const tail=element.cloneNode(false);tail.append(range.cloneContents());
    head.dataset.fragment=element.dataset.fragment||'0';tail.dataset.fragment=String(Number(head.dataset.fragment)+cut);
    // Geometry for a prefix ending at an explicit newline has an empty final
    // line in some WebKit versions. It remains source text, but does not add an
    // artificial visual gap at the page boundary.
    if(head.textContent.endsWith('\n'))head.dataset.trailingNewline='true';
    probe.replaceChildren(head);
    if(head.getBoundingClientRect().height>available+.5)throw new Error('A measured screenplay line exceeded its page.');
    return [head,tail.textContent.length?tail:null];
  }
  function openingHeight(group,probe) {
    probe.replaceChildren(group);let height=0;
    for(const child of group.children){const h=child.getBoundingClientRect().height;if(child.classList.contains('dialogue')||child.classList.contains('lyrics')){height+=Math.min(32,h);break;}height+=h;if(height>PAGE_HEIGHT)return PAGE_HEIGHT;}
    return Math.min(PAGE_HEIGHT,height);
  }
  function splitGroup(group,available,probe) {
    const head=group.cloneNode(false),tail=group.cloneNode(false);let used=0;
    const children=[...group.children];
    for(let i=0;i<children.length;i++) {
      const child=children[i];probe.replaceChildren(group.cloneNode(false));probe.firstChild.append(child);
      const height=child.getBoundingClientRect().height;
      if(used+height<=available+.5){head.append(child);used+=height;continue;}
      const holder=group.cloneNode(false);probe.replaceChildren(holder);holder.append(child);
      // Preserve the group's width context for dual-dialogue columns.
      const leafProbe=document.createElement('div');leafProbe.className=group.className;leafProbe.style.width=group.style.width;probe.replaceChildren(leafProbe);
      const [first,rest]=splitLeaf(child,available-used,leafProbe);
      if(first)head.append(first);if(rest)tail.append(rest);
      for(let j=i+1;j<children.length;j++)tail.append(children[j]);
      break;
    }
    return [head.children.length?head:null,tail.children.length?tail:null];
  }
  async function paginate(html,revision) {
    const staging=document.createElement('div');staging.className='measurement';staging.setAttribute('aria-hidden','true');staging.inert=true;
    const root=document.createElement('div');root.className='staged-pages';staging.append(root);
    const probe=document.createElement('div');probe.className='measure-probe';staging.append(probe);document.body.append(staging);
    const template=document.createElement('template');template.innerHTML=html;
    const elements=[...template.content.children];let page=null,number=0,used=0,fragments=0,sinceYield=performance.now();
    const check=()=>{if(revision!==state.requested)throw new Error('superseded');if(++fragments>MAX_FRAGMENTS)throw new Error('This screenplay exceeds the layout work limit.');};
    const fresh=title=>{page=newPage(root,title?0:++number,title);used=0;};
    const append=(element,height,gap)=>{if(gap)element.style.marginTop=gap+'px';else element.style.marginTop='0';page.append(element);used+=gap+height;};
    const measure=element=>{probe.replaceChildren(element);return element.getBoundingClientRect().height;};
    try {
      for(let index=0;index<elements.length;index++) {
        check();if(performance.now()-sinceYield>24){await tick();sinceYield=performance.now();check();}
        let element=elements[index];const kind=element.dataset.kind;
        if(kind==='page-break'){if(page&&used>0){page=null;used=0;}continue;}
        if(kind==='title') {
          const children=[...element.children];if(!children.length)continue;fresh(true);for(const child of children)child.classList.add('title-metadata');const lower=children.filter(c=>['contact','draft date','date'].includes(c.dataset.key));const upper=children.filter(c=>!lower.includes(c));
          element.replaceChildren(...upper,...lower);const height=measure(element);let top=height<=PAGE_HEIGHT-160?Math.max(96,(PAGE_HEIGHT-height)/3):0;
          for(let child of [...element.children]){
            const h=measure(child),isLower=lower.includes(child);let gap=used===0?top:16;
            if(isLower&&child===lower[0]&&height+top+96<=PAGE_HEIGHT)gap=Math.max(48,PAGE_HEIGHT-used-lower.reduce((s,c)=>s+measure(c)+16,0));
            if(used+gap+h>PAGE_HEIGHT&&used>0){fresh(true);gap=0;}
            let current=child;while(current){check();const available=PAGE_HEIGHT-used-gap;const [head,tail]=splitLeaf(current,available,probe);if(!head){fresh(true);gap=0;continue;}head.classList.add('title-metadata');append(head,measure(head),gap);current=tail;if(current){fresh(true);gap=0;}}
          }
          page=null;used=0;continue;
        }
        if(!page)fresh(false);
        let gap=0;
        if(kind==='blank')gap=0;
        if(kind==='scene') {const h=measure(element);let following=0;for(let j=index+1;j<elements.length;j++){const next=elements[j];if(next.dataset.kind==='page-break')break;if(next.dataset.kind==='blank'){following+=16;continue;}if(next.dataset.kind==='dialogue-group')following+=openingHeight(next,probe);else if(next.dataset.kind==='dual-dialogue'){following+=Math.max(0,...[...next.children].map(column=>{const clone=column.cloneNode(true);clone.classList.add('dual-column');clone.style.width='272px';return openingHeight(clone,probe);}));}else following+=Math.min(32,measure(next));break;}if(used&&used+h+following>PAGE_HEIGHT){fresh(false);gap=0;}}
        if(kind==='dialogue-group') {const opening=openingHeight(element,probe);if(used&&used+gap+opening>PAGE_HEIGHT){fresh(false);gap=0;}}
        if(kind==='dual-dialogue') {
          const columns=[...element.children];const dualProbe=document.createElement('div');dualProbe.className='dual-dialogue';probe.replaceChildren(dualProbe);
          for(const col of columns){col.style.width='272px';col.classList.add('dual-column');}
          let remaining=columns;let first=true;
          while(remaining.some(Boolean)) {
            layoutProgress.stage='dual-fragment';layoutProgress.pages=root.children.length;
            check();if(performance.now()-sinceYield>24){await tick();sinceYield=performance.now();check();}
            const oldLength=remaining.reduce((n,col)=>n+(col?.textContent.length||0),0);if(first&&used){const need=Math.max(...remaining.filter(Boolean).map(col=>{const clone=col.cloneNode(true);clone.style.width='272px';return openingHeight(clone,probe);}));if(used+gap+need>PAGE_HEIGHT){fresh(false);gap=0;}}
            const fragment=element.cloneNode(false);fragment.replaceChildren();let height=0;const next=[];
            for(let column=0;column<2;column++){
              const group=remaining[column];if(!group){const empty=document.createElement('div');empty.className='dialogue-group';fragment.append(empty);next.push(null);continue;}
              group.classList.add('dual-column');group.style.width='272px';
              const [head,tail]=splitGroup(group,PAGE_HEIGHT-used-gap,probe);
              if(head){head.classList.add('dual-column');head.style.width='272px';height=Math.max(height,measure(head));fragment.append(head);}else {const empty=document.createElement('div');empty.className='dialogue-group';fragment.append(empty);}
              next.push(tail);
            }
            if(height===0){if(used===0)throw new Error('Dual dialogue could not fit a text line on a page.');fresh(false);gap=0;remaining=next;continue;}
            if(next.reduce((n,col)=>n+(col?.textContent.length||0),0)>=oldLength)throw new Error('Dual dialogue pagination did not make progress.');
            append(fragment,height,gap);remaining=next;first=false;if(remaining.some(Boolean)){fresh(false);gap=0;}
          }
          continue;
        }
        let remaining=element;
        while(remaining) {
          check();if(performance.now()-sinceYield>24){await tick();sinceYield=performance.now();check();}const available=PAGE_HEIGHT-used-gap;const height=measure(remaining);
          if(height<=available+.5){append(remaining,height,gap);break;}
          const [head,tail]=kind==='dialogue-group'?splitGroup(remaining,available,probe):splitLeaf(remaining,available,probe);
          if(!head){remaining=tail;fresh(false);gap=0;continue;}
          append(head,measure(head),gap);remaining=tail;if(remaining){fresh(false);gap=0;}
        }
      }
      if(!root.children.length){fresh(false);const empty=document.createElement('div');empty.className='empty-script';empty.textContent='This screenplay is empty.';page.append(empty);}
      probe.remove();return {staging,root};
    } catch(error){staging.remove();throw error;}
  }
  function markIssues(root,issues) {
    const byID=new Map(),annotations=new Map();
    for(const block of root.querySelectorAll('[data-id]')){if(block.hasAttribute('data-issue')){block.removeAttribute('data-issue');block.removeAttribute('aria-label');}const list=byID.get(block.dataset.id)||[];list.push(block);byID.set(block.dataset.id,list);}
    for(const issue of issues){const blocks=byID.get(issue.blockID)||[];for(const block of blocks){const start=Number(block.dataset.fragment||0),end=start+block.textContent.length;const first=issue.displayOffset,last=Math.max(first,issue.displayEnd);if(issue.displayMapped&&(last<start||first>end||(first===end&&end>start&&block!==blocks.at(-1))))continue;block.dataset.issue=issue.severity;block.setAttribute('aria-label',issue.severity+': '+issue.message);if(issue.displayMapped&&last>first){const list=annotations.get(block)||[];list.push({start:Math.max(0,first-start),end:Math.min(end-start,last-start),severity:issue.severity});annotations.set(block,list);}if(!issue.displayMapped)break;}}
    for(const [block,ranges] of annotations){const nodes=textNodes(block);ranges.sort((a,b)=>b.start-a.start);let boundary=Infinity;for(const item of ranges){const end=Math.min(item.end,boundary);if(end<=item.start)continue;const a=point(nodes,item.start),b=point(nodes,end);if(!a||!b)continue;const range=document.createRange();range.setStart(...a);range.setEnd(...b);const mark=document.createElement('span');mark.className='issue-range '+item.severity.toLowerCase();mark.append(range.extractContents());range.insertNode(mark);boundary=item.start;}}
  }
  async function update(payload) {
    if(!payload||!Number.isSafeInteger(payload.revision)||typeof payload.html!=='string'||typeof payload.source!=='string')return;
    if(payload.revision<state.requested)return;state.requested=payload.revision;
    let result;
    try {
      await fonts();if(payload.revision!==state.requested)return;
      result=await paginate(payload.html,payload.revision);if(payload.revision!==state.requested){result.staging.remove();return;}
      markIssues(result.root,payload.issues||[]);const anchor=capture();const pages=$('pages');pages.replaceChildren(...result.root.children);result.staging.remove();
      state.revision=payload.revision;state.path=payload.path||'';state.source=payload.source;state.issues=payload.issues||[];state.outline=payload.outline||[];buildOutline();
      const matchingIssue=anchor.issue?state.issues.findIndex(issue=>issue.code===anchor.issue.code&&issue.marked===anchor.issue.marked&&issue.message===anchor.issue.message):-1;const oldIssue=state.selected>=0?state.selected:0;state.selected=state.issues.length?(matchingIssue>=0?matchingIssue:Math.min(oldIssue,state.issues.length-1)):-1;
      scale();refreshInspector(false);applyFind(false,anchor.find);restore(anchor);layoutProgress.stage='complete';updateActiveScene();followScene(state.followedKey!==state.activeScene?.key);updateActiveScene();reportLayout();
    } catch(error){result?.staging.remove();if(error.message!=='superseded'&&payload.revision===state.requested){status(`The screenplay could not be laid out. ${error.message} The previous view is retained.`);post({name:'error',revision:payload.revision,message:String(error.message)});}}
  }
  // The outline is flat in the DOM to bound work for arbitrarily deep Fountain
  // sections. Parent indexes preserve hierarchy; native buttons remain tabbable.
  function buildOutline() {
    const list=$('outline-list'),fragment=document.createDocumentFragment();
    const rendered=new Map();for(const node of document.querySelectorAll('#pages .scene'))if(!rendered.has(node.dataset.id))rendered.set(node.dataset.id,node);
    const pageLabels=new Map();let page=0;for(const slot of document.querySelectorAll('#pages .page-slot'))pageLabels.set(slot,slot.getAttribute('aria-label').startsWith('Title')?'Title':String(++page));
    const keys=new Set(state.outline.filter(entry=>entry.kind==='section').map(entry=>entry.key));state.collapsed=new Set([...state.collapsed].filter(key=>keys.has(key)));
    state.scenes=[];state.activeScene=null;
    for(let index=0;index<state.outline.length;index++) {
      const entry=state.outline[index],row=document.createElement('li'),button=document.createElement('button');
      entry.row=row;entry.button=button;entry.node=rendered.get(entry.id);row.style.setProperty('--outline-depth',String(Math.min(8,entry.depth)));row.className='outline-row '+entry.kind;button.type='button';button.dataset.outlineIndex=String(index);button.title=`Line ${entry.line}`;
      const title=document.createElement('span');title.className='outline-title';title.textContent=entry.title||(entry.kind==='section'?'Untitled section':'Untitled scene');
      if(entry.kind==='section') {
        const icon=document.createElementNS('http://www.w3.org/2000/svg','svg');icon.setAttribute('viewBox','0 0 16 16');icon.setAttribute('aria-hidden','true');const path=document.createElementNS(icon.namespaceURI,'path');path.setAttribute('d','M6 3l5 5-5 5');icon.append(path);button.append(icon,title);
        button.addEventListener('click',()=>{if(state.collapsed.has(entry.key))state.collapsed.delete(entry.key);else state.collapsed.add(entry.key);refreshOutlineVisibility();});
      } else {
        const number=document.createElement('span');number.className='outline-number';number.textContent=entry.number||String(state.scenes.length+1);number.setAttribute('aria-hidden','true');
        const page=document.createElement('small');page.className='outline-page';page.textContent='p. '+(pageLabels.get(entry.node?.closest('.page-slot'))||'—');page.setAttribute('aria-label',page.textContent.replace('p.','Page'));button.append(number,title,page);
        button.addEventListener('click',()=>{navigateScene(entry);if(innerWidth<=650&&!$('outline').hidden)toggleOutline();});state.scenes.push(entry);
      }
      row.append(button);fragment.append(row);
    }
    list.replaceChildren(fragment);$('outline-empty').hidden=state.scenes.length>0;refreshOutlineVisibility();refreshFollowStatus();
  }
  function refreshOutlineVisibility() {
    for(const entry of state.outline) {
      const parent=state.outline[entry.parent];entry.row.hidden=!!parent&&(parent.row.hidden||state.collapsed.has(parent.key));
      if(entry.kind==='section')entry.button.setAttribute('aria-expanded',String(!state.collapsed.has(entry.key)));
    }
  }
  function setActiveScene(entry,reveal=false) {
    if(state.activeScene!==entry) {
      state.activeScene?.button.removeAttribute('aria-current');state.activeScene=entry||null;
      entry?.button.setAttribute('aria-current','location');
    }
    if(reveal&&entry) {
      let parent=state.outline[entry.parent];while(parent){state.collapsed.delete(parent.key);parent=state.outline[parent.parent];}refreshOutlineVisibility();
      if(!$('outline').hidden)entry.button.scrollIntoView({block:'nearest'});
    }
  }
  function navigateScene(entry,reveal=false) {
    if(!entry?.node)return;
    reader.scrollTop+=entry.node.getBoundingClientRect().top-reader.getBoundingClientRect().top-24;
    setActiveScene(entry,reveal);
  }
  function updateActiveScene() {
    // Binary search the ordered scene headings; avoid scanning every scene on scroll.
    const top=reader.getBoundingClientRect().top+25;let lo=0,hi=state.scenes.length;
    while(lo<hi){const mid=(lo+hi)>>1;if(state.scenes[mid].node?.getBoundingClientRect().top<=top)lo=mid+1;else hi=mid;}
    setActiveScene(state.scenes[lo-1]);
  }
  function refreshFollowStatus() {
    $('follow-neovim').setAttribute('aria-pressed',String(state.followNeovim));
    $('follow-status').textContent=!state.followNeovim?'Following paused':!state.followLine?'Waiting for Neovim':`Neovim · line ${state.followLine}`;
  }
  function followScene(force=false) {
    refreshFollowStatus();if(!state.followNeovim||!state.followLine||state.requested!==state.revision)return;
    let lo=0,hi=state.scenes.length;while(lo<hi){const mid=(lo+hi)>>1;if(state.scenes[mid].line<=state.followLine)lo=mid+1;else hi=mid;}
    const scene=state.scenes[lo-1];
    if(!scene){state.followedKey=null;return;}
    if(force||state.followedKey!==scene.key){navigateScene(scene,true);state.followedKey=scene.key;}
  }
  function toggleOutline() {
    const anchor=capture();$('outline').hidden=!$('outline').hidden;
    if(!$('outline').hidden&&reader.clientWidth<640)$('inspector').hidden=true;
    scale();restore(anchor);reportLayout('view');
    if(!$('outline').hidden)(state.activeScene?.button||$('outline-list').querySelector('button')||$('outline-close')).focus({preventScroll:true});else reader.focus({preventScroll:true});
  }
  function exportDocument() {
    if(!state.fontReady||!state.revision||state.requested!==state.revision)throw new Error('Wait for the current screenplay to finish loading, then export again.');
    const pages=$('pages').cloneNode(true);
    for(const mark of pages.querySelectorAll('.find-match,.issue-range'))mark.replaceWith(...mark.childNodes);
    for(const node of pages.querySelectorAll('[data-issue],.issue-selected')){node.removeAttribute('data-issue');node.removeAttribute('aria-label');node.classList.remove('issue-selected');}
    pages.querySelectorAll('.empty-script').forEach(node=>node.remove());
    const style=document.querySelector('style').outerHTML;
    const printStyle='<style>:root{color-scheme:light;--scale:1;--page:#fff;--text:#000;--shadow:none}html,body{width:816px;height:auto;overflow:visible;margin:0;display:block;background:#fff;color:#000}#pages{width:816px;min-width:816px;padding:0;gap:0;display:block}.page-slot{width:816px;height:1056px;break-after:page}.page{transform:none;background:#fff;color:#000;box-shadow:none}.page-body{color:#000}::selection{background:transparent;color:#000}</style>';
    return {revision:state.revision,pages:pages.children.length,html:'<!doctype html><html lang="en"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src \'none\'; style-src \'unsafe-inline\'; font-src data:; img-src data:; connect-src \'none\'; base-uri \'none\'">'+style+printStyle+'</head><body>'+pages.outerHTML+'</body></html>'};
  }
  function clearFind() {for(const mark of document.querySelectorAll('#pages mark.find-match')){const parent=mark.parentNode;mark.replaceWith(...mark.childNodes);parent.normalize();}state.matches=[];state.match=-1;}
  function applyFind(scroll=true,preserved=null) {
    clearFind();state.query=$('find-query').value;
    if(!state.query){$('find-result').textContent='';return;}
    const escaped=state.query.replace(/[.*+?^${}()|[\]\\]/g,'\\$&');
    const expression=new RegExp(escaped,'giu');
    const blocks=[...document.querySelectorAll('#pages .block')].filter(block=>!block.querySelector('.block'));
    for(const block of blocks){
      const content=block.textContent;const hits=[];for(const hit of content.matchAll(expression)){if(hits.length>=10000-state.matches.length)break;hits.push(hit);}const marks=[],nodes=textNodes(block);
      for(let i=hits.length-1;i>=0;i--){const hit=hits[i],a=point(nodes,hit.index),b=point(nodes,hit.index+hit[0].length);if(!a||!b)continue;const range=document.createRange();range.setStart(...a);range.setEnd(...b);const mark=document.createElement('mark');mark.className='find-match';mark.append(range.extractContents());range.insertNode(mark);marks.unshift(mark);}
      state.matches.push(...marks);if(state.matches.length>=10000)break;
    }
    if(state.matches.length){state.match=0;if(preserved){const candidates=state.matches.filter(m=>m.closest('[data-fingerprint]')?.dataset.fingerprint===preserved.fingerprint);const chosen=candidates[Math.min(preserved.occurrence,candidates.length-1)];state.match=chosen?state.matches.indexOf(chosen):Math.min(preserved.index,state.matches.length-1);}const match=state.matches[state.match];match.classList.add('find-current');if(scroll)match.scrollIntoView({block:'center'});}
    $('find-result').textContent=state.matches.length?`${state.match+1} of ${state.matches.length}`:'No matches';
  }
  function nextFind(direction) {if(!state.matches.length)return;state.matches[state.match]?.classList.remove('find-current');state.match=(state.match+direction+state.matches.length)%state.matches.length;const mark=state.matches[state.match];mark.classList.add('find-current');mark.scrollIntoView({block:'center'});$('find-result').textContent=`${state.match+1} of ${state.matches.length}`;}
  function selectIssue(index,navigate=true) {
    if(!state.issues.length)return;state.selected=(index+state.issues.length)%state.issues.length;state.inspectorMode='issues';$('inspector').hidden=false;refreshInspector(navigate);scale();
  }
  function refreshInspector(navigate) {
    $('inspector-title').textContent=state.inspectorMode==='source'?'Source':`Issues${state.issues.length?' · '+state.issues.length:''}`;
    $('issues-tab').setAttribute('aria-pressed',String(state.inspectorMode==='issues'));$('source-tab').setAttribute('aria-pressed',String(state.inspectorMode==='source'));
    $('source-view').hidden=state.inspectorMode!=='source';$('issue-list').hidden=state.inspectorMode==='source';$('issue-detail').hidden=state.inspectorMode==='source';
    const list=$('issue-list');list.replaceChildren();
    for(let index=0;index<state.issues.length;index++){const issue=state.issues[index];const button=document.createElement('button');button.type='button';button.className='issue-row '+issue.severity.toLowerCase();button.setAttribute('aria-pressed',String(index===state.selected));const label=document.createElement('span');label.className='issue-severity';label.textContent=issue.severity.toLowerCase()==='warning'?'Warning':'Problem';const message=document.createElement('span');message.textContent=issue.message;const location=document.createElement('small');location.textContent=`Line ${issue.line}, column ${issue.column}`;button.append(label,message,location);button.addEventListener('click',()=>selectIssue(index));list.append(button);}
    if(!state.issues.length){const empty=document.createElement('p');empty.className='no-issues';empty.textContent='No markup issues found. Open Source to inspect notes and structure.';list.append(empty);}
    const issue=state.issues[state.selected],detail=$('issue-detail');detail.replaceChildren();document.querySelectorAll('.issue-selected').forEach(n=>n.classList.remove('issue-selected'));
    if(issue){const heading=document.createElement('h3');heading.textContent=`Line ${issue.line}, column ${issue.column}`;const source=document.createElement('pre'),mark=document.createElement('mark');mark.textContent=issue.marked||' ';source.append(document.createTextNode(issue.before),mark,document.createTextNode(issue.after));const suggestion=document.createElement('p');suggestion.textContent=issue.suggestion;detail.append(heading,source,suggestion);const fragments=[...document.querySelectorAll('#pages [data-id]')].filter(n=>n.dataset.id===issue.blockID);let block=fragments.find(n=>issue.displayOffset>=Number(n.dataset.fragment||0)&&issue.displayOffset<Number(n.dataset.fragment||0)+n.textContent.length)||fragments.at(-1);if(!block){const blocks=[...document.querySelectorAll('#pages [data-start]')];block=blocks.find(n=>Number(n.dataset.start)>=issue.originalStart)||blocks.at(-1);}if(block){block.classList.add('issue-selected');if(navigate)block.scrollIntoView({block:'center'});}}
    if(state.inspectorMode==='source'){$('source-view').textContent=state.source;}
    $('copy-location').disabled=!state.path;
  }
  function command(name,value) {
    switch(name){
      case 'outline':toggleOutline();break;
      case 'follow-neovim':state.followNeovim=!state.followNeovim;followScene(true);reportLayout('view');break;
      case 'follow-line':if(Number.isSafeInteger(value)&&value>0&&value<=150000){state.followLine=value;followScene();}break;
      case 'select-all':{const active=document.activeElement;if(active?.matches('input,textarea')){active.select();break;}const target=active&&$('inspector').contains(active)?(state.inspectorMode==='source'?$('source-view'):$('issue-detail')):$('pages');const selection=window.getSelection(),range=document.createRange();range.selectNodeContents(target);selection.removeAllRanges();selection.addRange(range);break;}
      case 'find':$('findbar').hidden=false;$('find-query').focus();$('find-query').select();break;
      case 'find-next':nextFind(1);break;case 'find-previous':nextFind(-1);break;
      case 'zoom-in':case 'zoom-out':{const anchor=capture();state.explicitZoom=Math.max(.5,Math.min(2,Math.round((state.zoom+(name==='zoom-in'?.1:-.1))*100)/100));scale();restore(anchor);reportLayout('view');break;}
      case 'zoom-reset':{const anchor=capture();state.explicitZoom=1;scale();restore(anchor);reportLayout('view');break;}
      case 'zoom-fit':{const anchor=capture();state.explicitZoom=null;scale();restore(anchor);reportLayout('view');break;}
      case 'issues':if(reader.clientWidth<640)$('outline').hidden=true;$('inspector').hidden=!$('inspector').hidden;state.inspectorMode='issues';refreshInspector(false);scale();if(!$('inspector').hidden)($('issue-list').querySelector('button')||$('issues-tab')).focus();break;
      case 'next-issue':selectIssue(state.selected+1);break;case 'previous-issue':selectIssue(state.selected-1);break;
      case 'source':if(reader.clientWidth<640)$('outline').hidden=true;$('inspector').hidden=false;state.inspectorMode='source';refreshInspector(false);scale();$('source-view').focus();break;
      case 'top':reader.scrollTop=0;break;case 'bottom':reader.scrollTop=reader.scrollHeight;break;
      case 'page-up':reader.scrollTop-=reader.clientHeight*.5;break;case 'page-down':reader.scrollTop+=reader.clientHeight*.5;break;
      case 'theme':if(['system','light','dark'].includes(value)){if(value==='system')delete document.documentElement.dataset.theme;else document.documentElement.dataset.theme=value;}break;
    }
  }
  function inspect() {
    const pages=[...document.querySelectorAll('#pages .page')];const blocks=[...document.querySelectorAll('#pages [data-fingerprint]')];
    const pageGeometry=pages.map(page=>{const body=page.querySelector('.page-body');const rect=page.getBoundingClientRect(),bodyRect=body.getBoundingClientRect();const children=[...body.children];const maxBottom=Math.max(bodyRect.top,...children.map(child=>child.getBoundingClientRect().bottom));return {width:Math.round(rect.width/state.zoom),height:Math.round(rect.height/state.zoom),bodyBottom:Math.round((bodyRect.top-rect.top)/state.zoom+864),maxBottom:Math.round((maxBottom-rect.top)/state.zoom)};});
    const text=$('pages').textContent;
    return {outlineVisible:!$('outline').hidden,scenes:state.scenes.length,activeScene:state.activeScene?.id||null,followNeovim:state.followNeovim,followLine:state.followLine,layoutProgress,revision:state.revision,requested:state.requested,pages:pages.length,scriptPages:pages.filter(p=>!p.parentElement.getAttribute('aria-label').startsWith('Title')).length,fontReady:state.fontReady,overflowCount:pageGeometry.filter(g=>g.maxBottom>g.bodyBottom+1).length,blockCount:blocks.length,textLength:text.length,textHash:hash(text),zoom:state.zoom,issues:state.issues.length,pageGeometry,blocks:blocks.slice(0,100).map(b=>({id:b.dataset.id,kind:b.dataset.kind,fingerprint:b.dataset.fingerprint,text:b.textContent.slice(0,100)}))};
  }
  document.addEventListener('click',event=>{const action=event.target.closest('[data-action]')?.dataset.action;if(action)post({name:'action',action});});
  $('find-query').addEventListener('input',()=>applyFind());$('find-query').addEventListener('keydown',event=>{if(event.key==='Enter'){event.preventDefault();nextFind(event.shiftKey?-1:1);}if(event.key==='Escape'){$('findbar').hidden=true;reader.focus();}});
  $('find-next').addEventListener('click',()=>nextFind(1));$('find-previous').addEventListener('click',()=>nextFind(-1));$('find-close').addEventListener('click',()=>{$('findbar').hidden=true;reader.focus();});
  $('inspector-close').addEventListener('click',()=>{$('inspector').hidden=true;scale();reader.focus();});$('source-tab').addEventListener('click',()=>command('source'));$('issues-tab').addEventListener('click',()=>{state.inspectorMode='issues';refreshInspector(false);});
  $('copy-location').addEventListener('click',()=>{const issue=state.issues[state.selected];post({name:'action',action:'copy-location',location:state.path+':'+(issue?.line||1)+':'+(issue?.column||1)});});
  $('outline-close').addEventListener('click',toggleOutline);$('follow-neovim').addEventListener('click',()=>command('follow-neovim'));
  $('outline-list').addEventListener('keydown',event=>{
    const button=event.target.closest('button');if(!button)return;const index=Number(button.dataset.outlineIndex),entry=state.outline[index];
    if(event.key==='Escape'){event.preventDefault();toggleOutline();return;}
    if(event.key==='ArrowLeft'||event.key==='ArrowRight') {
      event.preventDefault();if(entry.kind==='section'&&event.key==='ArrowRight'&&state.collapsed.has(entry.key)){state.collapsed.delete(entry.key);refreshOutlineVisibility();}
      else if(entry.kind==='section'&&event.key==='ArrowLeft'&&!state.collapsed.has(entry.key)){state.collapsed.add(entry.key);refreshOutlineVisibility();}
      else if(event.key==='ArrowLeft')state.outline[entry.parent]?.button.focus();
      else if(entry.kind==='section')state.outline[index+1]?.button.focus();return;
    }
    if(!['ArrowUp','ArrowDown','Home','End'].includes(event.key))return;event.preventDefault();const visible=state.outline.filter(item=>!item.row.hidden),at=visible.indexOf(entry);const next=event.key==='Home'?0:event.key==='End'?visible.length-1:Math.max(0,Math.min(visible.length-1,at+(event.key==='ArrowDown'?1:-1)));visible[next]?.button.focus();
  });
  let scrollPending=false;reader.addEventListener('scroll',()=>{if(scrollPending)return;scrollPending=true;requestAnimationFrame(()=>{scrollPending=false;updateActiveScene();});},{passive:true});
  let previousG=0;document.addEventListener('keydown',event=>{if(event.target.matches('input,textarea'))return;if(event.metaKey&&event.key.toLowerCase()==='f'){event.preventDefault();command('find');return;}if(event.ctrlKey&&(event.key==='u'||event.key==='d')){event.preventDefault();command(event.key==='u'?'page-up':'page-down');return;}if(!event.metaKey&&!event.ctrlKey&&!event.altKey){if(event.key==='g'){if(performance.now()-previousG<700){command('top');previousG=0;}else previousG=performance.now();}else if(event.key==='G')command('bottom');}});
  new ResizeObserver(()=>{const anchor=capture();scale();restore(anchor);}).observe(reader);
  globalThis.KOF={update,begin:revision=>{if(Number.isSafeInteger(revision)&&revision>state.requested)state.requested=revision;},unchanged:revision=>{if(revision===state.requested&&state.revision){state.revision=revision;followScene();reportLayout('view');}},exportDocument,command,action:command,status,setStatus:status,inspect};
  scale();post({name:'ready'});
})();
