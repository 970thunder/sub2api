<script setup lang="ts">
import {ref,onMounted,onBeforeUnmount,computed} from 'vue'
const props=defineProps<{disabled?:boolean;busy?:boolean;preview?:boolean}>()
const emit=defineEmits<{open:[];finish:[]}>()
const field=ref<HTMLDivElement>(),canvas=ref<HTMLCanvasElement>(),packet=ref<HTMLButtonElement>()
const flight=ref({x:'0px',y:'0px'})
const amount=ref(0),number=ref(0),elapsed=ref(0),playing=ref(false),mute=ref(localStorage.getItem('ny27-audio')!=='yes')
const title=computed(()=>({2:'好运相伴',5:'五福临门',20:'大吉大利',100:'鸿运至尊'} as Record<number,string>)[amount.value])
let frame=0,start=0,audio:AudioContext|undefined,media:MediaQueryList,observer:ResizeObserver
let w=0,h=0,light=false,visible=true
const tau=2*Math.PI
const seeds=Array.from({length:320},()=>[Math.random(),Math.random(),Math.random(),Math.random()])
function toggle(){mute.value=!mute.value;localStorage.setItem('ny27-audio',mute.value?'no':'yes');if(!mute.value)initSound()}
function initSound(){if(!mute.value && window.AudioContext){audio??=new AudioContext();void audio.resume()}}
function chime(freq:number){
 if(!audio||mute.value)return
 const a=audio.currentTime,g=audio.createGain(),o=audio.createOscillator()
 o.frequency.value=freq;g.gain.setValueAtTime(.065,a);g.gain.exponentialRampToValueAtTime(.0001,a+.42)
 o.connect(g);g.connect(audio.destination);o.start();o.stop(a+.45)
}
function tilt(e:PointerEvent){
 if(media.matches||playing.value||e.pointerType==='touch')return
 const b=packet.value!.getBoundingClientRect()
 packet.value!.style.transform='rotateY('+((e.clientX-b.left)/b.width-.5)*24+'deg) rotateX('+(.5-(e.clientY-b.top)/b.height)*20+'deg)'
}
function reset(){if(packet.value)packet.value.style.transform=''}
function trigger(){if(playing.value||props.disabled||props.busy)return;initSound();reset();amount.value=0;emit('open')}
function skip(){if(!playing.value)return;playing.value=false;number.value=amount.value;elapsed.value=3150;emit('finish')}
function show(prize:number){
 if(!mute.value)initSound()
 amount.value=prize;number.value=0;elapsed.value=0;playing.value=true;start=performance.now()
 const origin=field.value!.getBoundingClientRect()
 const to=document.querySelector('.hy-funds')?.getBoundingClientRect()
 flight.value={x:((to?.width?to.left+to.width/2:innerWidth-34)-(origin.left+origin.width/2))+'px',y:((to?.width?to.top+to.height/2:34)-(origin.top+origin.height/2))+'px'}
 if(media.matches)skip();else{chime(440);restart()}
}
defineExpose({show,trigger})
function restart(){cancelAnimationFrame(frame);if(!media.matches)frame=requestAnimationFrame(paint);else {skip();canvas.value?.getContext('2d')?.clearRect(0,0,w,h)}}
function paint(t:number){
 if(!canvas.value)return
 frame=requestAnimationFrame(paint)
 if(!visible&&!playing.value)return
 if(playing.value){
 const prev=elapsed.value;elapsed.value=t-start
 if(prev<1250&&elapsed.value>=1250)chime(amount.value>=20?1100:880)
 number.value=Math.round(amount.value*(1-Math.pow(1-Math.min(1,Math.max(0,(elapsed.value-2050)/600)),3)))
 if(elapsed.value>=3150)skip()
 }
 const ctx=canvas.value.getContext('2d')!
 ctx.clearRect(0,0,w,h)
 const ms=elapsed.value
 const blast=playing.value&&ms>=1250
 const count=blast?(amount.value===100?315:amount.value===20?225:amount.value===5?135:70):64
 for(let i=0;i<(light?count>>1:count);i++){
 const [a,b,c,d]=seeds[i]!
 let x=w*a,y=(b*h+t*.018*(c+1))%h,r=1+c*2,alpha=.25+.38*d
 if(playing.value&&ms<650){
 const s=Math.pow(ms/650,3);x+=(w*.5-x)*s;y+=(h*.52-y)*s
 }
 if(blast){
 const fire=i%3===0&&amount.value>=20
 const p=(ms-1250-(fire?Math.floor(d*3)*275:0))/1000
 if(p<0)continue
 const radius=(1-Math.exp(-p*3.4))*(fire?108:Math.min(w*.55,350))*(.38+c)
 x=w*(fire?(i%2?.22:.78):.5)+Math.cos(a*tau)*radius
 y=h*(fire?.26:.49)+Math.sin(a*tau)*radius+p*p*(fire?40:162)
 r*=fire?1:1.8;alpha=Math.max(0,1-p*.65)
 }
 ctx.save();ctx.translate(x,y);ctx.rotate(t*.002+a*6);ctx.globalAlpha=alpha
 ctx.fillStyle=i%5===0?'#fffde6':amount.value===20&&i%4===0?'#e4aeff':i%2?'#ffc047':'#ffe4a3'
 if(blast&&i%7===1){
 ctx.scale(Math.abs(Math.cos(t/140+d*10))+.12,1);ctx.beginPath();ctx.arc(0,0,r*2.2,0,tau);ctx.fill();ctx.strokeStyle='#db7822';ctx.lineWidth=2;ctx.stroke()
 }else ctx.fillRect(0,0,r*.68,r*2)
 ctx.restore()
 }
}
onMounted(()=>{
 media=matchMedia('(prefers-reduced-motion: reduce)');media.addEventListener('change',restart)
 light=navigator.hardwareConcurrency<=4
 observer=new ResizeObserver(()=>{
 if(!canvas.value)return
 w=canvas.value.clientWidth;h=canvas.value.clientHeight;visible=w>0&&h>0
 const scale=light?1:Math.min(devicePixelRatio,2)
 canvas.value.width=w*scale;canvas.value.height=h*scale
 canvas.value.getContext('2d')?.scale(scale,scale)
 })
 observer.observe(field.value!);restart()
})
onBeforeUnmount(()=>{media.removeEventListener('change',restart);observer.disconnect();cancelAnimationFrame(frame);void audio?.close()})
</script>
<template>
<div ref="field" class="ny-sky" :class="['prize'+amount,{playing,shown:amount&&!playing,lit:elapsed>=1250,unsealed:elapsed>=650}]">
 <div class="sun"></div><div class="rays"></div><div class="halo"></div>
 <svg viewBox="0 0 1000 200" preserveAspectRatio="none" class="peaks" aria-hidden="true">
 <defs><linearGradient id="ny-ridge" x2="0" y2="1"><stop stop-color="#cf5835"/><stop offset="1" stop-color="#540c21"/></linearGradient></defs>
 <path fill="url(#ny-ridge)" d="M0 5 93 82 129 59 220 110 260 87 370 160 615 170 760 74 803 93 885 33 928 56 1000 0V200H0Z"/>
 <path fill="#700f26" d="M0 58 50 94 95 81 180 130 273 105 430 180H560L750 120 792 136 910 70 944 84 1000 37V200H0Z"/>
 <g fill="none" stroke="#ffd197" opacity=".36">
 <path v-for="i in 15" :key="i" :transform="'translate(0 '+i*4+')'" d="M-40 69Q40 47 145 124T336 163Q490 144 587 165T820 122T1040 64"/>
 </g></svg>
 <div class="stage">
 <button ref="packet" class="packet" aria-label="拆红包" :disabled="disabled||busy||playing" @click="trigger" @pointermove="tilt" @pointerleave="reset">
 <span class="back"></span>
 <span :aria-hidden="!amount || elapsed<2050" class="note" aria-live="polite"><em>{{title}}</em><strong>+{{number}}</strong><small>{{preview?'动画预览 · 不入账':'额度已到账'}}</small></span>
 <span class="pocket">
 <svg viewBox="0 0 210 240" aria-hidden="true">
 <defs><pattern id="ny-waves" width="32" height="16" patternUnits="userSpaceOnUse">
 <path d="M0 16a16 16 0 0 1 32 0M4 16a12 12 0 0 1 24 0M8 16a8 8 0 0 1 16 0M12 16a4 4 0 0 1 8 0" fill="none" stroke="#ffca74" stroke-width=".65"/></pattern></defs>
 <path d="M0 107 Q90 188 210 93V240H0Z" fill="url(#ny-waves)" opacity=".35"/>
 <path fill="#971125" stroke="#ffc681" d="M0 144 53 194 91 170 124 200 176 151 210 182V250H0Z"/>
 <g stroke="#ffdf9d" fill="none"><path v-for="i in 10" :key="i" :transform="'translate(0 '+i*3+')'" d="M-2 182Q24 167 70 199T155 201T215 193" opacity=".68"/></g>
 </svg></span>
 <span class="lid"></span>
 <span class="stamp">{{busy?'…':'開'}}</span>
 <svg class="dragon" viewBox="0 0 250 300" aria-hidden="true">
 <g fill="none" stroke="#ffda82" stroke-linecap="round"><path d="M41 54 Q-2 83 22 136T12 228Q6 298 130 277T224 228Q170 176 225 111Q255 70 197 47" stroke-width="6" stroke-dasharray="4 5"/>
 <path d="M42 60Q13 32 3 50Q19 22 39 35L24 9L57 36L82 43L70 53L43 47Q74 78 88 59M202 48Q248 52 233 92Q257 18 190 39L211 6L170 42L197 60Q151 81 159 46" stroke-width="3"/></g></svg>
 </button>
 </div>
 <canvas ref="canvas" aria-hidden="true"></canvas>
 <Teleport to="body"><span v-if="playing&&elapsed>=2650" class="fly" :style="{'--dx':flight.x,'--dy':flight.y,left:(field?.getBoundingClientRect().left||0)+w/2+'px',top:(field?.getBoundingClientRect().top||0)+h/2+'px'}">✦</span></Teleport>
 <button class="sound" type="button" :aria-pressed="!mute" @click="toggle">{{mute?'音效关':'音效开'}}</button>
 <button v-if="playing" class="skip" @click="skip">跳过动画 →</button>
</div>
</template>
<style scoped>
.ny-sky{position:relative;isolation:isolate;height:396px;overflow:hidden;display:grid;place-items:center;color:#ffe1a0;--glow:#ff9326;background:radial-gradient(ellipse at 50% 75%,#c43e23 0%,transparent 64%)}
.ny-sky canvas,.peaks{position:absolute;width:100%;inset:auto 0 0;pointer-events:none;height:100%}.peaks{height:44%;opacity:.88;z-index:-1}
.stage{perspective:1100px;transform:translateY(18px)}
.sun,.halo,.rays{position:absolute;border-radius:100%;width:316px;height:316px;pointer-events:none}
.sun{background:linear-gradient(152deg,#5d1222,#380a1c 65%,#e94f26);border:2px solid #ffdf9d;box-shadow:inset 0 -10px 36px #ff743f,0 0 15px #fff1ac,0 0 68px var(--glow);transition:.5s}
.halo{width:344px;height:344px;border:1px dashed #ffdf9380;outline:1px solid #ffdf9340;outline-offset:9px;animation:orbit 85s linear infinite}
.rays{background:repeating-conic-gradient(#ffd47450 0deg,transparent 2deg 9deg);opacity:0;transition:.45s;transform:scale(3)}
.playing:not(.lit){background-color:#31001866}.lit .rays{opacity:.6}.prize2 .rays{opacity:0}.prize5 .halo{box-shadow:0 0 24px #fd8}.prize20{--glow:#d779ff}.prize20.lit .sun{background:#47134f}.prize100.lit .sun{background:radial-gradient(white,#ffe694,#ff8a00);transform:scale(1.3)}
.packet{position:relative;display:block;width:204px;height:238px;border-radius:21px;transform-style:preserve-3d;transition:transform .18s;outline-offset:8px}
.packet:not(:disabled):hover{filter:brightness(1.1)}.packet:active{scale:.95}
.packet>span{position:absolute;display:grid;place-items:center}
.back,.pocket,.lid{inset:0;border-radius:inherit;box-shadow:inset 0 0 0 1px #ffcb6e,0 22px 44px #340716aa;background:linear-gradient(126deg,#ed4724,#a30214 62%,#f43c24)}
.back{background:#6e0014}.pocket{overflow:hidden;clip-path:polygon(0 14%,50% 43%,100% 14%,100% 100%,0 100%)}
.pocket:after{content:'';position:absolute;inset:0;background:linear-gradient(115deg,transparent 25%,#fff7c740,transparent 60%);transform:translateX(-100%);transition:transform .7s}.packet:hover .pocket:after{transform:translateX(100%)}
.lid{height:40%;background:linear-gradient(16deg,#b40916,#ff6237);border-bottom:3px solid #ffd282;border-radius:20px 20px 55% 55%;transform-origin:top;transition:transform .6s;box-shadow:0 6px 16px #68001188}
.stamp{top:58px;left:66px;width:72px;height:72px;color:#9b390f;font:bold 34px serif;border-radius:50%;border:4px double #bd742c;box-shadow:0 4px 0 #bb631e,0 10px 15px #77051380,inset 0 1px 6px white;background:linear-gradient(140deg,#ffc055,#fff8bb,#ed9c33);text-shadow:1px 1px #fff0aa}
.note{inset:10px 13px 28px;border:5px double #d59a4f;border-radius:13px;background:radial-gradient(ellipse,#fffbee,#ffdf95);color:#961328;opacity:0;transition:.55s;padding:20px 0;line-height:1}
.note strong{font:bold 60px Georgia;text-shadow:0 3px white}.note em{font:700 19px serif;letter-spacing:4px}
.dragon{position:absolute;inset:-26px -23px;width:250px;opacity:0;pointer-events:none}
.prize100.lit .dragon{opacity:1;filter:drop-shadow(0 1px 3px #b04600);animation:trace 1.2s ease-out}
.ny-sky:not(.playing,.shown) .stage{animation:bob 4s ease-in-out infinite}
.playing .stage{animation:charge .65s both}.unsealed .lid{transform:rotateX(176deg)}.unsealed .stamp{transform:rotateY(550deg) scale(2);opacity:0;transition:.6s}
.lit .note{opacity:1;transform:translateY(-88px) translateZ(40px)}.lit .pocket{transform:translateY(45px);transition:.5s}.lit .lid,.lit .back{opacity:0;transition:opacity .36s}.lit .stage{transform:translateY(50px)}
.lit .halo{animation:shock .8s both}.shown .note{transition:none}
.sound,.skip{position:absolute;top:0;right:12px;font-size:12px;color:#fff2c5;padding:12px;min-height:44px;background:#40081c73;border-radius:24px}.skip{right:auto;left:12px}
.fly{position:fixed;z-index:999;pointer-events:none;color:#ffbf36;text-shadow:0 0 14px #fff1a3;font-size:36px;animation:fly .5s ease-in both}
@keyframes fly{to{transform:translate(var(--dx),var(--dy)) scale(.2)}}
@keyframes orbit{to{transform:rotate(360deg)}}
@keyframes trace{from{stroke-dashoffset:220;transform:scale(.6);opacity:0}}
@keyframes shock{0%{transform:scale(.7);box-shadow:0 0 24px #fff}100%{transform:scale(1.7);opacity:0}}
@keyframes bob{50%{transform:translateY(6px);filter:drop-shadow(0 0 19px #ffaf4066)}}
@keyframes charge{0%{scale:1}20%{scale:.91}35%{scale:1.04}100%{scale:1;filter:drop-shadow(0 0 24px #ffcf6e)}}
@media(max-width:580px){.ny-sky{height:356px}.stage{scale:.86}.halo,.sun{width:274px;height:274px}.sound,.skip{padding:7px}}
@media(prefers-reduced-motion:reduce){.ny-sky *{animation:none!important;transition:none!important}}
</style>
