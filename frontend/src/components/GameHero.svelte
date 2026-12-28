<script lang="ts">
  import type { ArtworkView } from '../lib/view'
  import { EMPTY_IMAGE, loadArtwork, placeholderArtwork } from '../lib/artwork'
  import Artwork from './Artwork.svelte'

  export let gameId: string
  export let gameName: string
  export let versionLabel: string
  export let detail: string
  export let hint = ''

  let coverTarget: 'hero' | 'card' = 'hero'
  let artwork: ArtworkView = placeholderArtwork('')
  let artRequest = 0
  let artworkFor = ''

  /** 封面管理默认收起：它会把 Hero 下方撑开，不该常驻。 */
  let coverOpen = false

  // ── 派生：素材 ─────────────────────────────────────────
  // 只认属于当前游戏的结果：切游戏时旧请求可能后返回
  $: heroField =
    gameId && artwork.GameID === gameId
      ? artwork.Hero
      : {
          state: 'unknown' as const,
          value: EMPTY_IMAGE,
          message: gameId ? '正在读取素材' : '还没有选择游戏',
        }

  async function refreshArtwork(id: string) {
    const request = ++artRequest
    if (!id) {
      artwork = placeholderArtwork('', '还没有选择游戏')
      artworkFor = ''
      return
    }
    artworkFor = id
    const view = await loadArtwork(id)
    // 期间换了游戏就丢弃这次结果，避免旧图盖住新游戏
    if (artworkFor !== id || request !== artRequest) return
    artwork = view
  }

  // 切游戏即换素材（不等待、不阻塞其他内容）
  $: if (gameId !== artworkFor) {
    void refreshArtwork(gameId)
  }
</script>

<section class="hero">
  <div class="hero-art">
    <Artwork field={heroField} name={gameName} kind="hero" gameId={gameId} />
  </div>
  <div class="hero-veil" aria-hidden="true"></div>
  <div class="hero-body">
    <p class="eyebrow">当前游戏 <span>{gameId.toUpperCase()}</span></p>
    <h1>{gameName}</h1>
    <p class="ident">
      <span class="mono">{versionLabel}</span>
      <span title={hint}>{detail}</span>
    </p>
    <slot />
  </div>
  {#if gameId}
    <button class="cover-btn" aria-expanded={coverOpen} on:click={() => (coverOpen = !coverOpen)}>
      {coverOpen ? '收起封面设置' : '更换封面'}
    </button>
  {/if}
</section>

{#if coverOpen && gameId}
  <section class="panel covers">
    <div class="segments" role="group" aria-label="封面类型">
      <button aria-pressed={coverTarget === 'hero'} on:click={() => coverTarget = 'hero'}>总览封面</button>
      <button aria-pressed={coverTarget === 'card'} on:click={() => coverTarget = 'card'}>游戏库卡片</button>
    </div>
    {#key coverTarget}
      <Artwork field={coverTarget === 'hero' ? heroField : artwork.Card} name={gameName}
        kind="thumb" target={coverTarget} gameId={gameId} editable on:updated={() => refreshArtwork(gameId)} />
    {/key}
  </section>
{/if}

<style>
  .hero { position: relative; overflow: hidden; isolation: isolate; border-radius: var(--radius-hero); border: 1px solid var(--line); }
  .hero-art, .hero-veil { position: absolute; inset: 0; z-index: -1; }
  .hero-veil { background: linear-gradient(90deg, var(--bg) 0%, color-mix(in srgb, var(--bg) 80%, transparent) 38%, transparent 82%); }
  .hero-body { padding: clamp(24px, 4vh, 52px) 4%; }
  .eyebrow, .ident { color: var(--muted); font-size: 13px; }
  .eyebrow { letter-spacing: .12em; }
  .eyebrow span { color: var(--color-brand-hover); margin-left: 8px; }
  h1 { font-size: clamp(28px, 3vw, 46px); margin: 6px 0; letter-spacing: .035em; }
  .ident, button { display: flex; align-items: center; gap: 10px; }
  .hero-body :global(.hero-actions) {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-3);
    margin: var(--space-6) 0 var(--space-2);
  }
  .hero-body :global(.hero-actions button) {
    min-height: 46px;
    padding: 10px 24px;
    font-size: var(--text-md);
  }
  .hero-body :global(.reason) {
    color: var(--color-text-secondary);
    max-width: 58%;
    font-size: var(--text-sm);
    overflow-wrap: anywhere;
  }
  @media (max-height: 800px) {
    .hero-body :global(.hero-actions) { margin-block: 14px var(--space-2); }
    .hero-body :global(.hero-actions button) { min-height: 44px; padding: 9px 22px; }
  }
  @container workspace (max-width: 740px) {
    .hero-body :global(.reason) { max-width: 76%; }
  }
  .ident span + span { border-left: 1px solid var(--color-border-strong); padding-left: 12px; }
  .cover-btn { position: absolute; top: 16px; right: 16px; background: var(--color-scrim); font-size: 12px; }
  .covers { display: grid; gap: 12px; padding: 16px 20px; }
</style>
