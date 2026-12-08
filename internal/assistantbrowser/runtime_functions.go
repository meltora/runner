package assistantbrowser

const (
	titleFunction = `function(){return typeof document.title==="string"?document.title:""}`

	textPresentFunction = `function(text){return !!document.body&&String(document.body.innerText).includes(text)}`

	probeFunction = `function(){` +
		`const e=this.nodeType===1?this:this.parentElement;` +
		`if(!e||!e.isConnected)return{found:false};` +
		`const r=e.getBoundingClientRect();const s=getComputedStyle(e);` +
		`const x=r.left+r.width/2,y=r.top+r.height/2;` +
		`let t=document.elementFromPoint(x,y);while(t&&t!==e){t=t.parentNode||t.host||null}` +
		`const tag=String(e.localName||"");const type=String(e.getAttribute("type")||"").toLowerCase();` +
		`const fixed=["button","checkbox","color","file","hidden","image","radio","range","reset","submit"];` +
		`return{found:true,tag:tag,` +
		`visible:r.width>0&&r.height>0&&s.visibility!=="hidden"&&s.display!=="none",` +
		`disabled:e.matches(":disabled"),` +
		`editable:e.isContentEditable||tag==="textarea"||(tag==="input"&&!fixed.includes(type)),` +
		`readOnly:!!e.readOnly,covered:t!==e,x:x,y:y}}`

	clearFunction = `function(){` +
		`if(this.isContentEditable){this.textContent=""}else if("value" in this){this.value=""}` +
		`this.dispatchEvent(new Event("input",{bubbles:true}));return true}`

	selectFunction = `function(values){` +
		`if(this.localName!=="select")return"not_select";` +
		`const o=Array.from(this.options);const picked=[];` +
		`for(const v of values){const m=o.find(x=>x.value===v)||o.find(x=>x.label===v);if(!m)return"missing";if(!picked.includes(m))picked.push(m)}` +
		`const keep=this.multiple?picked:picked.slice(0,1);` +
		`for(const x of o)x.selected=keep.includes(x);` +
		`this.dispatchEvent(new Event("input",{bubbles:true}));` +
		`this.dispatchEvent(new Event("change",{bubbles:true}));return"ok"}`
)
