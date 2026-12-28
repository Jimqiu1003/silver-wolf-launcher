<script lang="ts">
  import { createEventDispatcher } from 'svelte'
  import { api, errText } from '../lib/api'
  import type { ArtworkImage, Field } from '../lib/view'

  // 素材显示组件（P3）。
  //
  // 三条不可省的行为：
  //   1. **四态齐全**。ok 才渲染图；unknown / unavailable / error 一律回落占位块
  //      并给出原因，不允许空白，也不允许把"读不到"画成"没有素材"。
  //   2. **破图兜底**。内置图是后端生成的 URI，用户替换的也可能是坏路径。
  //      一张坏图不能让整页变成裂图——on:error 直接回落到纯色块 + 首字。
  //      这不是防御性编程洁癖：Hero 占满整屏宽度，一张裂图就是整页废掉。
  export let field: Field<ArtworkImage>
  export let name = ''
  /**
   * hero：由父容器给高度（总览大图）
   * card：按 16:9 自适应（游戏库卡片）
   * thumb：固定高度横条（设置面板里的预览，不撑高面板）
   */
  export let kind: 'hero' | 'card' | 'thumb' = 'hero'
  export let gameId = ''
  export let editable = false
  // thumb 只决定布局，不能作为素材存储键。
  export let target: 'hero' | 'card' = kind === 'card' ? 'card' : 'hero'
  let picking = false
  $: busy = picking || resetting || applying

  async function browse() {
    picking = true
    try {
      const selected = await api.browse('选择封面图片', 'image')
      if (selected) path = selected
    } catch (e) {
      message = errText(e)
    } finally {
      picking = false
    }
  }

  const dispatch = createEventDispatcher<{ updated: void }>()

  let broken = false
  let shownUri = ''
  let path = ''
  let applying = false
  let message = ''
  let resetting = false

  $: img = field?.value ?? { URI: '', Width: 0, Height: 0, IsDefault: false }
  $: usable = field?.state === 'ok'
  // URI 变了就清掉破图标记：否则换好图之后仍然显示色块
  $: if (img.URI !== shownUri) {
    shownUri = img.URI
    broken = false
  }
  $: showImage = usable && !!img.URI && !broken
  $: isDefault = img.IsDefault === true
  $: fallbackNote = broken
    ? '图片无法加载，已回落到占位图'
    : usable
      ? ''
      : (field?.message ?? '素材状态未知')

  /** 首字：汉字取原字，拉丁字母转大写，与 GameSwitcher 的占位一致。 */
  function initial(text: string): string {
    const t = (text || gameId || '?').trim()
    return t ? t.slice(0, 1).toUpperCase() : '?'
  }

  function onError() {
    broken = true
  }

  async function apply() {
    const src = path.trim()
    if (!src || applying) return
    applying = true
    message = '正在应用…'
    try {
      // 绑定可能还没上线：方法缺失也要给出可读的原因，而不是抛到控制台
      const fn = (api as { setArtwork?: (g: string, k: string, s: string) => Promise<string> })
        .setArtwork
      if (typeof fn !== 'function') {
        message = '素材服务尚未就绪，暂时无法替换图片'
      } else {
        message = (await fn(gameId, target, src)) || '已应用'
        path = ''
        dispatch('updated')
      }
    } catch (e) {
      message = errText(e)
    } finally {
      applying = false
    }
  }

  async function revert() {
    if (resetting) return
    resetting = true
    message = '正在恢复…'
    try {
      const fn = (api as { resetArtwork?: (g: string, k: string) => Promise<string> }).resetArtwork
      if (typeof fn !== 'function') {
        message = '素材服务尚未就绪，暂时无法恢复默认图'
      } else {
        message = (await fn(gameId, target)) || '已恢复默认图'
        dispatch('updated')
      }
    } catch (e) {
      message = errText(e)
    } finally {
      resetting = false
    }
  }
</script>

<div class="art" data-kind={kind}>
  {#if showImage}
    <img
      class:builtin={isDefault}
      src={img.URI}
      alt=""
      width={img.Width || undefined}
      height={img.Height || undefined}
      on:error={onError}
    />
  {:else}
    <div class="fallback" role="img" aria-label={`${name || gameId || '游戏'} 素材占位`}>
      <span class="initial" aria-hidden="true">{initial(name)}</span>
      {#if fallbackNote}<span class="note">{fallbackNote}</span>{/if}
    </div>
  {/if}
</div>

{#if editable && field?.state === 'ok'}
  <div class="settings">
    <p class="hint">
      {#if isDefault}
        当前是内置占位图。填入本地图片的完整路径可替换（PNG / JPEG / WebP / GIF，不超过 2 MiB）；
        图片会被复制到程序数据目录，源文件删除后仍可用。
      {:else}
        当前使用自定义图片。恢复默认会退回内置占位图，程序内的副本会删除，原图保留。
      {/if}
    </p>

    <div class="row">
      <input
        class="mono"
        type="text"
        placeholder="C:\Pictures\{target}.png"
        bind:value={path}
        aria-label="图片路径" disabled={busy}
      />
      <button disabled={busy} on:click={browse}>浏览</button>
      <button on:click={apply} disabled={busy || !path.trim()}>
        {applying ? '应用中…' : '应用'}
      </button>
      {#if !isDefault}
        <button class="quiet" on:click={revert} disabled={busy}>
          {resetting ? '恢复中…' : '恢复默认'}
        </button>
      {/if}
    </div>

    {#if message}<p class="hint msg">{message}</p>{/if}
  </div>
{/if}

<style>
  .art {
    position: relative;
    width: 100%;
    height: 100%;
    min-height: 0;
    overflow: hidden;
    background: var(--color-elevated);
  }

  /* Hero 由父容器给高度；卡片按 16:9 自适应；thumb 固定横条（避免把面板撑高） */
  .art[data-kind='card'] {
    aspect-ratio: 16 / 9;
    height: auto;
  }
  .art[data-kind='thumb'] {
    height: 148px;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-card);
  }

  img {
    display: block;
    width: 100%;
    height: 100%;
    object-fit: cover;
    /* Hero 的构图重点在画面上部（角色头部、天际线），容器比源图更扁，
       居中裁切会把头切掉（实测）。卡片是竖构图，保持居中。 */
    object-position: center 30%;
  }

  /* 破图与"没有素材"共用同一个占位：纯色块 + 首字，不用渐变、不引入新色相 */
  .fallback {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: var(--space-1);
    width: 100%;
    height: 100%;
    min-height: 96px;
    padding: var(--space-4);
    background: var(--color-elevated);
  }

  .initial {
    font-size: var(--text-2xl);
    font-weight: var(--weight-semibold);
    color: var(--color-text-secondary);
            /* 光标不会被读屏读两次：外层已有 aria-label */
    user-select: none;
  }
  .art[data-kind='card'] img.builtin { object-position: center; }
  .art[data-kind='hero'] .initial { font-size: var(--text-hero); }

  .note {
    font-size: var(--text-xs);
    color: var(--color-text-muted);
    text-align: center;
  }

  .settings {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    padding: var(--space-3) 0 0;
  }

  .hint {
    font-size: var(--text-xs);
    color: var(--color-text-muted);
    line-height: var(--leading-normal);
  }
  .hint.msg { color: var(--color-text-secondary); }

  .row {
    display: flex;
    gap: var(--space-2);
  }
  .row input { flex: 1; min-width: 0; }
  .row button { flex: none; }
</style>


