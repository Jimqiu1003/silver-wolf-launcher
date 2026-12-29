<script lang="ts">
  import { tick } from 'svelte'
  import { placeholderArtwork } from '../lib/artwork'
  import { galleryFor, coverField, remember, getChoice, originalID, type Gallery, type CoverSlot, type Choice } from '../lib/posters'
  import Artwork from './Artwork.svelte'
  import NavIcon from '../shell/NavIcon.svelte'

  export let gameId: string
  export let gameName: string
  export let versionLabel: string
  export let detail: string
  export let hint = ''

  const names: Record<string,string> = {hsr:'Honkai : Star Rail',genshin:'Genshin Impact',wuwa:'Wuthering Waves',zzz:'Zenless Zone Zero'}
  let gallery: Gallery = {original: placeholderArtwork(''), posters:[],warning:''}
  let hero: Choice = {id:originalID,focus:42}
  let card: Choice = {...hero}
  let coverTarget: CoverSlot = 'hero'
  let dialog: HTMLDialogElement
  let trigger: HTMLButtonElement
  let coverOpen = false, warning = ''
  let request = 0
  $: selected = coverTarget === 'hero' ? hero : card
  $: poster = gallery.posters.find(p => p.id === hero.id)
  $: index = gallery.posters.findIndex(p => p.id === hero.id)
  $: original = coverTarget === 'hero' ? gallery.original.Hero : gallery.original.Card
  $: heroField = coverField(gallery,'hero',hero)
  $: if (gameId) void refresh(gameId)

  async function refresh(id: string) {
    const serial = ++request
    if (id !== gallery.original.GameID) {
      gallery = {original:placeholderArtwork(id),posters:[],warning:''}
      warning = ''
    }
    const next = await galleryFor(id)
    if (request !== serial || id !== gameId || id !== next.original.GameID) return
    gallery = next
    hero = getChoice(next,'hero')
    card = getChoice(next,'card')
  }

  function choose(target: CoverSlot, choice: Choice) {
    warning = remember(gameId,target,choice) ? '' : '无法保存偏好，本次选择仅在当前页面生效。'
    if (target === 'hero') {
      hero = choice
      card = getChoice(gallery,'card')
    } else card = choice
  }
  function step(delta: number) {
    const count = gallery.posters.length
    if (!count) return
    const next = index < 0 ? (delta > 0 ? 0 : count-1) : (index + delta + count) % count
    choose('hero',{id:gallery.posters[next].id,focus:42})
  }
  async function openCovers() {
    coverTarget = 'hero'
    coverOpen = true
    await tick()
    if (typeof dialog?.showModal === 'function') dialog.showModal()
    else dialog?.setAttribute('open','')
  }
  function closed() { coverOpen = false; trigger?.focus() }
  function close() {
    if (typeof dialog?.close === 'function') dialog.close()
    else closed()
  }
  async function updated(target:CoverSlot) {
    choose(target,{id:originalID,focus:target === 'hero' ? 24 : 50})
    await refresh(gameId)
  }
</script>

<section class="hero" aria-labelledby="current-label current-game">
  <span class="visually-hidden" id="current-label">当前游戏</span>
  <div class="hero-art" style:--focus={hero.focus + '%'}>
    {#key heroField.value.URI}
      <Artwork field={heroField} name={gameName} kind="hero" {gameId}/>
    {/key}
  </div>
  <div class="hero-veil" aria-hidden="true"></div>
  <div class="hero-body">
    {#if names[gameId]}<p class="mast-name" aria-hidden="true">{names[gameId]}</p>{/if}
    <h1 id="current-game">{gameName}</h1>
    <p class="ident"><span>{versionLabel}</span><span title={hint}>{detail}</span></p>
    <slot />
  </div>
  {#if gameId}
    <div class="gallery-controls">
      {#if gallery.posters.length > 1}
        <button title="上一张海报" aria-label="上一张海报" on:click={() => step(-1)}><NavIcon name="prev" size={16}/></button>
        <span class="counter" aria-live="polite" title={poster?.name ?? '原封面'}>
          {index < 0 ? '原图' : String(index+1).padStart(2,'0')} <span>/ {String(gallery.posters.length).padStart(2,'0')}</span>
        </span>
        <button title="下一张海报" aria-label="下一张海报" on:click={() => step(1)}><NavIcon name="next" size={16}/></button>
      {/if}
      <button class="cover-btn" bind:this={trigger} aria-haspopup="dialog" aria-expanded={coverOpen} on:click={openCovers}>
        <NavIcon name="photo" size={16}/>更换封面
      </button>
    </div>
  {/if}
</section>
{#if warning && !coverOpen}<p class="warn" role="status">{warning}</p>{/if}

{#if coverOpen}
  <dialog bind:this={dialog} aria-labelledby="poster-title" on:close={closed}>
    <header>
      <div><h2 id="poster-title">{gameName} · 封面</h2><p class="dim">选择后立即生效，仅保存在本机</p></div>
      <button class="quiet" aria-label="关闭封面设置" on:click={close}><NavIcon name="close"/></button>
    </header>
    <div class="segments" role="group" aria-label="封面类型">
      <button aria-pressed={coverTarget === 'hero'} on:click={() => coverTarget = 'hero'}>总览封面</button>
      <button aria-pressed={coverTarget === 'card'} on:click={() => coverTarget = 'card'}>游戏库卡片</button>
    </div>
    {#if gallery.warning || warning}<p class="warn" role="status">{warning || gallery.warning}</p>{/if}
    {#if gallery.posters.length}
      <div class="choices" role="group" aria-label="本地海报">
        {#each gallery.posters as p (p.id)}
          <button aria-pressed={selected.id === p.id} on:click={() => choose(coverTarget,{id:p.id,focus:coverTarget === 'card' ? (p.focus ?? 50) : 42})}>
            <img decoding="async" loading="lazy" src={p.url} alt=""/>
            <span>{p.name}</span>
            {#if selected.id === p.id}<NavIcon name="check" size={16}/>{/if}
          </button>
        {/each}
        {#if original.state === 'ok'}
          <button aria-pressed={selected.id === originalID} on:click={() => choose(coverTarget,{id:originalID,focus:coverTarget === 'hero' ? 24 : 50})}>
            <img loading="lazy" src={original.value.URI} alt=""/>
            <span>{original.value.IsDefault ? '内置封面' : '我的封面'}</span>
            {#if selected.id === originalID}<NavIcon name="check" size={16}/>{/if}
          </button>
        {/if}
      </div>
    {/if}
    <div class="position" class:portrait={coverTarget==='card'} style:--focus={selected.focus + '%'}>
      <div class="framing"><Artwork field={coverField(gallery,coverTarget,selected)} name={gameName} kind="hero" {gameId}/></div>
      <label>{coverTarget === 'hero' ? '上下取景' : '左右取景'}<input aria-label="画面位置" type="range" min="0" max="100" value={selected.focus}
        on:input={e => choose(coverTarget,{id:selected.id,focus:e.currentTarget.valueAsNumber})}/></label>
    </div>
    <details open={!gallery.posters.length}>
      <summary>使用本地图片</summary>
      {#key coverTarget}
        <Artwork field={original} name={gameName} kind="thumb" target={coverTarget} {gameId} editable
          on:updated={() => updated(coverTarget)}/>
      {/key}
    </details>
    <footer><button class="primary" on:click={close}>完成</button></footer>
  </dialog>
{/if}

<style>
  .hero {
    position:relative; isolation:isolate; overflow:hidden; display:flex; align-items:flex-end;
    min-height:clamp(306px,49vh,610px); margin-inline:calc(-1 * var(--bleed,0px));
    padding:clamp(52px,9vh,130px) var(--bleed,0px) clamp(28px,5.5vh,64px);
    color:var(--color-text);
  }
  .hero-art,.hero-veil { position:absolute; inset:0; z-index:-1; }
  .hero-art :global(img),.framing :global(img) { object-position: 58% var(--focus); }
  .hero-art :global(img) { animation:reveal 320ms var(--ease); }
  @keyframes reveal { from {opacity:.42;} to {opacity:1;} }
  .hero-veil {
    background:linear-gradient(90deg, var(--hero-shade) 0%, var(--hero-partial) 27%, transparent 74%),
      linear-gradient(0deg,var(--bg),transparent 40%);
  }
  .hero-body { flex:1; min-width:0; }
  h1 { font-size:clamp(38px,4.3vw,76px); line-height:1.25; font-weight:700; letter-spacing:.025em; margin:6px 0 10px; }
  .mast-name { display:flex; align-items:center; gap:12px; color:var(--hero-text); text-transform:uppercase;
    font-weight:600; font-size:11px; line-height:18px; letter-spacing:.22em; }
  .mast-name::before {content:''; width:24px; height:2px; background:currentColor;}
  .ident,.hero-body :global(.hero-actions),.gallery-controls,button,header,.position,.position label,footer {display:flex;align-items:center;}
  .ident { gap:12px; color:var(--hero-text); font-size:var(--text-control); font-variant-numeric:tabular-nums; }
  .ident span+span { border-left:1px solid var(--hero-rule); padding-left:12px; line-height:1; }
  .hero-body :global(.hero-actions) { flex-wrap:wrap; gap:12px; margin:clamp(18px,3.8vh,40px) 0 11px; }
  .hero-body :global(.hero-actions button) {
    justify-content:center; display:inline-flex; gap:10px; align-items:center;
    min-height:48px; min-width:136px; padding:10px 23px; font-size:var(--text-md);
    border-radius:var(--radius-control); font-weight:600;
  }
  .hero-body :global(.hero-actions button.primary:not(:disabled)) {
    background:var(--hero-button); border-color:transparent; color:var(--hero-ink); min-width:164px;
  }
  .hero-body :global(.hero-actions button.primary:hover:not(:disabled)) {background:var(--color-brand-hover);}
  .hero-body :global(.hero-actions button.primary:not(:disabled))::before {
    content:''; border:6px solid transparent; border-left:10px solid currentColor; border-right:0;
  }
  .hero-body :global(.reason) { color:var(--hero-text); max-width:min(48%,510px); overflow-wrap:anywhere; font-size:var(--text-control); }
  .gallery-controls { position:absolute; bottom:clamp(28px,5.5vh,64px);right:var(--bleed,0px);
    padding:3px; background:var(--hero-controls); border:1px solid var(--hero-rule);
    backdrop-filter:blur(14px); border-radius:var(--radius-card); }
  .gallery-controls button { padding:0 10px; border:0; min-height:34px; gap:7px; background:transparent; font-size:var(--text-sm); }
  .gallery-controls button:hover {background:var(--color-surface-active);}
  .counter {font-size:var(--text-sm);font-variant-numeric:tabular-nums;}
  .counter span {color:var(--hero-text);}
  .cover-btn:not(:first-child)::before {content:'';height:15px;width:1px;background:var(--hero-rule);margin-right:5px;}
  dialog {
    width:min(810px,90%); max-height:88%; overflow:auto; padding:22px 26px;
    border:1px solid var(--color-border-strong); border-radius:var(--radius-card);
    background:var(--color-base-bg); color:var(--text); box-shadow:0 18px 80px var(--color-scrim);
  }
  dialog::backdrop {background:var(--color-scrim);backdrop-filter:blur(10px);}
  header, .position {justify-content:space-between;gap:16px;}
  header {margin-bottom:18px;}
  h2 {font-size:var(--text-lg);}
  header p {font-size:var(--text-sm);}
  .choices {display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:12px;margin:18px 0;}
  .choices button {display:grid;grid-template-columns:1fr auto;min-width:0;overflow:hidden;padding:0;gap:4px;
    background:transparent;text-align:left;border:1px solid var(--line);}
  .choices button[aria-pressed=true] {border-color:var(--accent);background:var(--accent-soft);color:var(--color-brand-hover);}
  .choices img {grid-column:1/-1;aspect-ratio:16/9;width:100%;object-fit:cover;display:block;}
  .choices span {margin:4px 10px 8px;white-space:nowrap;font-size:var(--text-control);overflow:hidden;text-overflow:ellipsis;}
  .choices :global(svg) {margin-right:10px;}
  .position {margin-block:16px;}
  .framing {flex:1;min-width:0;overflow:hidden;border-radius:var(--radius-control);aspect-ratio:3.1;}
  .portrait .framing {flex:0 0 92px;aspect-ratio:2/3;}
  .portrait .framing :global(img) {object-position:var(--focus) center;}
  .position label {flex:1;gap:12px;font-size:var(--text-control);}
  input {min-width:0;flex:1;accent-color:var(--accent);}
  summary {cursor:pointer; padding-block:14px;}
  details {border-top:1px solid var(--line);}
  footer {justify-content:flex-end;margin-top:12px;}
  footer button {min-width:90px;justify-content:center;}
  @container workspace (max-width:760px) {
    .hero {flex-direction:column;align-items:start;justify-content:end;gap:16px;padding-block:34px 16px;}
    .hero-body {width:100%;flex:none;}
    .gallery-controls {position:static;align-self:end;}
    .hero-body :global(.reason){max-width:75%;}
    .choices {grid-template-columns:repeat(2,minmax(0,1fr));}
  }
  @media(prefers-reduced-motion:reduce){.hero-art :global(img){animation:none;}}
</style>
