// Rewind 2026. Finite entrances settle on pause, ambient motion follows the player.
const out = 'cubic-bezier(.19,1,.26,1)';
const glide = 'cubic-bezier(.56,.02,.15,1)';
function play(node, frames, duration, delay = 0, easing = out) {
  return node?.animate(frames, { duration, delay, easing, fill: 'backwards' });
}
// a soft rise out of a little blur: for content that arrives while a cover is still flying in
const soft = (node, delay, distance = 12) => play(node, [
  {opacity:0, transform:'translateY('+distance+'px)', filter:'var(--blur-in,blur(6px))'},
  {opacity:1, transform:'none', filter:'blur(0)'}
], 560, delay, 'cubic-bezier(.2,.8,.2,1)');
const reveal = (node, delay, distance = 14) => play(node, [
  {opacity:0, transform:'translateY('+distance+'px)', clipPath:'inset(0 0 98% 0)'},
  {opacity:1, transform:'none', clipPath:'inset(-12% -8%)'}
], 590, delay);

// Roll the digits on top of the original line. Never change the width of a date or unit.
function roll(title, delay) {
  const part = title?.firstChild;
  const number = part?.nodeType === 3 && part.data.match(/^[0-9][0-9.,]*/)?.[0];
  if (!number || !title.matches('.wr-fact .big:not(.word)')) return;
  const range = document.createRange();
  const box = title.getBoundingClientRect();
  const slots = [];
  for (let i=0; i<number.length; i++) {
    if (!/\d/.test(number[i])) continue;
    range.setStart(part,i);
    range.setEnd(part,i+1);
    const pos = range.getBoundingClientRect();
    slots.push({left:pos.left-box.left, width:pos.width, digit:Number(number[i])});
  }
  if (!slots.length || box.height > parseFloat(getComputedStyle(title).lineHeight)*1.5) return;
  const layer = document.createElement('span');
  layer.className = 'wr-dials';
  layer.setAttribute('aria-hidden','true');
  title.append(layer);
  const end = delay + 640 + 55 * slots.length;
  const unit = document.createElement('span');
  unit.textContent = part.data;
  unit.setAttribute('aria-hidden','true');
  unit.style.clipPath = 'inset(0 0 0 '+(slots.at(-1).left+slots.at(-1).width)+'px)';
  unit.className='wr-unit';
  title.append(unit);
  title.classList.add('rolling');
  slots.forEach(({left,width,digit},i)=>{
    const slot = document.createElement('span');
    slot.style.cssText = 'left:'+left+'px;width:'+width+'px';
    const strip = document.createElement('span');
    slot.append(strip);
    layer.append(slot);
    for(let n=4;n>=0;n--){
      const cell = document.createElement('span');
      cell.textContent = (digit+10-n)%10;
      cell.style.backgroundPositionX = -left+'px';
      cell.style.backgroundSize = box.width+'px 100%';
      strip.append(cell);
    }
    strip.style.transform = 'translateY(-80%)';
    play(strip,[{transform:'none'},{transform:'translateY(-80%)'}],620+i*55,delay,out);
  });
  const a = play(layer,[{opacity:1},{opacity:1}],end);
  a.onfinish = () => {
    title.classList.remove('rolling');
    unit.remove();
    layer.remove();
  };
}

// Carry the real artwork between layouts. Use a separate layer so the outgoing
// slide can fade without clipping the image at its original bounds.
function carry(frame, source, target, poster = false) {
  const r = source.getBoundingClientRect(), q = target.getBoundingClientRect();
  const box = frame.getBoundingClientRect();
  if (!q.width || !r.width) return;
  const ghost = source.cloneNode(true);
  if (poster) ghost.getContext('2d').drawImage(source,0,0);
  ghost.setAttribute('aria-hidden','true');
  ghost.classList.add('wr-flight');
  Object.assign(ghost.style,{left:r.left-box.left+'px',top:r.top-box.top+'px',width:r.width+'px',height:r.height+'px'});
  frame.append(ghost);
  const x = q.left+q.width/2-r.left-r.width/2;
  const y = q.top+q.height*(poster ? 395/960 : .5)-r.top-r.height/2;
  const k = q.width*(poster ? 524/540 : 1)/r.width;
  const duration = poster ? 1080 : 620;
  source.style.visibility='hidden';
  if (!poster) play(target,[{opacity:0},{opacity:0}],duration-16);
  const a = play(ghost,[
    {transform:'none',opacity:1},
    {transform:'translate('+x*.64+'px,'+(y*.57-12)+'px) scale('+(1+(k-1)*.6)+')',offset:.52,opacity:1},
    {transform:'translate('+x+'px,'+y+'px) scale('+k+')',opacity:poster?0:1}
  ],duration,0,poster?glide:'cubic-bezier(.45,0,.2,1)');
  a.effect.updateTiming({fill:'both'}); // stay on the landing spot until removed, no one-frame flash back to the start
  a.onfinish = () => ghost.remove();
}

function converge(old, title) {
  const end = title.getBoundingClientRect();
  const number = title.textContent.match(/^[0-9.,]+/)?.[0];
  const images = [...old.querySelectorAll('.wr-reel img')].filter(im=>im.naturalWidth);
  // Print the actual covers inside the digits at the moment the reel folds up.
  if (number && images.length) {
    const mosaic = document.createElement('span');
    mosaic.className = 'wr-print';
    mosaic.textContent = number;
    mosaic.setAttribute('aria-hidden','true');
    const tile = document.createElement('canvas');
    tile.width=tile.height=192;
    const g=tile.getContext('2d');
    for(let i=0;i<16;i++) g.drawImage(images[i%images.length],i%4*48,Math.floor(i/4)*48,48,48);
    try {
      mosaic.style.backgroundImage = 'url('+tile.toDataURL('image/jpeg',.85)+')';
      title.append(mosaic);
      const flash = play(mosaic,[{opacity:0},{opacity:1,offset:.21},{opacity:.9,offset:.56},{opacity:0}],700,370,'linear');
      flash.onfinish=()=>mosaic.remove();
    } catch { /* An external image without CORS can still travel with the reel. */ }
  }
  const covers = [...old.querySelectorAll('.wr-reel .sl:not([hidden])')];
  for (const [i,cover] of covers.entries()) {
    const r = cover.getBoundingClientRect();
    const x = end.left+Math.min(end.width,end.height)*(i+.5)/covers.length-r.left-r.width/2;
    const y = end.top+end.height/2-r.top-r.height/2;
    play(cover,[{translate:'0 0',scale:1},{translate:x+'px '+y+'px',scale:.12,opacity:0}],535,0,glide);
  }
  const reel = old.querySelector('.wr-reel');
  if (reel) reel.style.maskImage='none';
  for(const node of old.querySelectorAll('.wr-rewind-title,.wr-rewind-foot')) {
    node.animate([{opacity:1},{opacity:0}],{duration:210,fill:'forwards'});
  }
}

function scatter(old, art) {
  const heading = old.querySelector('h2');
  const from = heading.getBoundingClientRect();
  const to = art.getBoundingClientRect();
  const box = old.getBoundingClientRect();
  const radius = Math.min(to.width*280/390,to.height)*.41;
  const x = from.left-box.left, y = from.top-box.top;
  for(let i=0;i<20;i++) {
    const ray = document.createElement('i');
    ray.className='wr-trace';
    const theta=i*Math.PI/10;
    const left=x+from.width*((i*7)%20+.5)/20;
    const top=y+from.height*.5;
    const dx=to.left-box.left+to.width/2+radius*Math.sin(theta)-left;
    const dy=to.top-box.top+to.height/2-radius*Math.cos(theta)-top;
    ray.style.cssText='left:'+left+'px;top:'+top+'px;background:var(--ed-'+(i%3+1)+')';
    old.append(ray);
    play(ray,[{opacity:0,transform:'scale(.3)'},{opacity:1,offset:.25},
      {opacity:0,transform:'translate('+dx+'px,'+dy+'px) rotate('+i*18+'deg)'}],680,i*5,glide);
  }
  old.querySelectorAll('.wr-fact,.wr-copy').forEach(n=>n.animate([{opacity:1},{opacity:0}],{duration:240,fill:'forwards'}));
}

export function transition(frame, old, slide, forward) {
  const from = old?.dataset.scene, to = slide.dataset.scene;
  const find = s=>slide.querySelector(s);
  const signal = find('.wr-signal');
  const poster = find('.wr-card');
  const merge = from==='intro' && to==='6';
  const burst = from==='6' && ['0','daylight'].includes(to);
  const quiet = from==='2' && to==='3';
  const handoff = poster && old?.querySelector('.wr-signal canvas');
  const hero = '.wr-hero > :first-child', first = '.wr-list li:first-child :is(.av,.sl)';
  const matched = old && Math.abs(Number(slide.dataset.index)-Number(old.dataset.index)) === 1 && (forward ? old.querySelector(hero) && find(first) : old.querySelector(first) && find(hero));
  const delay = merge ? 240 : quiet ? 540 : burst ? 280 : old ? 115 : 0;
  if (old) {
    if (matched) carry(frame,old.querySelector(forward?hero:first),matched);
    if (handoff) carry(frame,handoff,poster,true);
    if (merge) converge(old,find('h2'));
    if (burst) scatter(old,find('.wr-art'));
    if (quiet) {
      old.querySelectorAll('[data-move=grow]').forEach((bar,i,list)=>{
        const col=i%(list.length/3);
        bar.animate([{opacity:1},{opacity:0}],{duration:185,delay:col*430/(list.length/3),fill:'forwards'});
      });
      old.querySelector('.wr-copy').animate([{opacity:1},{opacity:0}],{duration:220,fill:'forwards'});
    }
    const fade = matched
      ? old.animate([{opacity:1},{opacity:0,transform:'translateY(-10px)'}],{duration:220,fill:'forwards',easing:'ease-in'})
      : old.animate([{opacity:1},{opacity:0}],{
        duration:quiet||merge||burst?155:260,delay:merge?390:burst?605:quiet?515:0,fill:'forwards',easing:'ease-out'
      });
    fade.onfinish=()=>old.remove();
  }
  if(signal) return;
  if(poster) {
    play(poster,[{opacity:0,transform:'scale(.94)'},{opacity:1,transform:'none'}],780,handoff?420:0);
    reveal(find('.wr-act'),handoff?820:240);
    return;
  }
  const title = find('.wr-copy h2');
  if (!merge) roll(title,delay+60);
  for(const [i,node] of slide.querySelectorAll('.wr-copy > *, .wr-rank-title > *, .wr-rewind-title > *, .wr-rewind-foot').entries()){
    if (merge && node===title) play(node,[{opacity:0,transform:'scale(.88)'},{opacity:1,transform:'none'}],390,365);
    else if (matched) soft(node,170+70*i);
    else reveal(node,delay+65*i);
  }
  for(const [i,row] of slide.querySelectorAll('li').entries()){
    if(i===0 && matched){
      for(const child of row.children) if(child!==matched) soft(child,400,6);
    }else if(matched) soft(row,300+i*70,14);
    else play(row,[{opacity:0,transform:'translateX('+(forward?24:-24)+'px)'},{opacity:1,transform:'none'}],510,(matched?325:delay)+i*65);
  }
  const portraits = to==='7';
  for(const [i,node] of slide.querySelectorAll('.wr-picture > *:first-child').entries()){
    play(node,[{opacity:0,transform:'perspective(700px) translateZ('+(portraits?(i%2?95:-260):-70)+'px) rotate('+(i%2?6:-6)+'deg)'},
      {opacity:1,transform:'none'}],portraits?970:670,delay+75*i);
  }
  for (const node of slide.querySelectorAll('.wr-spot,.wr-art,.wr-reel,.wr-clue,.wr-picture strong')) {
    play(node,[{opacity:0},{opacity:1}],410,delay);
  }
}

// Reveal the pre-rendered year in chronological order. Only the leading light
// and the mask change each frame, never the hundreds of individual strokes.
export function signalPlayer(slide, draw, w, colors) {
  const canvas = slide.querySelector('.wr-signal canvas');
  const g = canvas.getContext('2d');
  const full = canvas.cloneNode();
  full.getContext('2d').drawImage(canvas,0,0);
  const base = canvas.cloneNode();
  draw(base.getContext('2d'), {...w,longestStreak:0}, colors,540,540,530);
  const ring = canvas.parentElement;
  reveal(ring.querySelector('h2'),2900);
  reveal(ring.querySelector('.wr-signal-label'),3110);
  reveal(slide.querySelector('.wr-signal-head'),3420);
  reveal(slide.querySelector('.wr-signal-copy'),3650);
  play(ring.querySelector('.wr-orbits'),[{opacity:0},{opacity:.13}],1200,2800);
  ring.animate([{scale:1},{scale:1.021}],{duration:3150,direction:'alternate',iterations:Infinity,easing:'ease-in-out'});
  const clamp = v=>Math.max(0,Math.min(1,v));
  const top = -Math.PI/2;
  let done = false;
  return ms=>{
    if(done) return;
    g.clearRect(0,0,1080,1080);
    if(ms>=3330) {
      g.drawImage(full,0,0);
      done=true;
      return;
    }
    const p = clamp((ms-560)/2180);
    const angle = top + Math.PI*2*(.22*p+.78*p*p);
    g.save();
    g.beginPath();
    g.moveTo(540,540);
    g.arc(540,540,540,top,angle);
    g.clip();
    g.drawImage(base,0,0);
    g.restore();
    g.save();
    g.globalAlpha=clamp((ms-2740)/590);
    g.drawImage(full,0,0);
    g.restore();
    const radius=302*(1-(1-clamp((ms-240)/340))**3);
    const x=540+Math.cos(angle)*radius, y=540+Math.sin(angle)*radius;
    const glow=g.createRadialGradient(x,y,0,x,y,76);
    glow.addColorStop(0,colors.ink);
    glow.addColorStop(.14,colors.ice+'c0');
    glow.addColorStop(1,colors.violet+'00');
    g.save();
    g.globalAlpha=clamp(ms/220)*clamp((2970-ms)/270);
    g.fillStyle=glow;
    g.fillRect(x-76,y-76,152,152);
    g.fillStyle=colors.ink;
    g.beginPath();
    g.arc(x,y,9,0,2*Math.PI);
    g.fill();
    g.restore();
  };
}
