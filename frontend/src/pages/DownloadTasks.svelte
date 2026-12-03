<script lang="ts">
  import { api, errText } from '../lib/api'
  import type { DownloadTask, DownloadsView } from '../lib/view'
  import StateBlock from '../components/StateBlock.svelte'

  export let view: DownloadsView | null
  export let onRefresh: () => Promise<void>
  export let summary = false

  const pending = ['queued', 'running', 'verifying', 'paused', 'failed']
  $: tasks = view?.value?.tasks ?? []
  $: rows = summary ? tasks.filter((task) => pending.includes(task.state)).slice(0, 6) : tasks

  let busy = ''
  let cancelId = ''
  let error = ''

  async function act(task: DownloadTask, action: (id: string) => Promise<void>) {
    if (busy) return
    busy = task.id
    error = ''
    cancelId = ''
    try {
      await action(task.id)
    } catch (e) {
      error = errText(e)
    } finally {
      await onRefresh()
      busy = ''
    }
  }
</script>

{#if error}<p class="banner" role="alert">{error}</p>{/if}
{#if !view}
  <StateBlock state="loading" title="正在读取下载任务" />
{:else if view.state !== 'ok' && view.state !== 'unavailable'}
  <StateBlock state={view.state === 'error' ? 'error' : 'unavailable'} title="无法读取下载任务"
    message={view.message} actionLabel="重试" onAction={onRefresh} />
{:else if !rows.length}
  <StateBlock state="empty" title={summary ? '没有待处理的下载任务' : '暂无下载任务'} />
{:else}
  <ul aria-label="下载任务">
    {#each rows as task (task.id)}
      <li class="panel">
        <strong>{task.assetName}</strong>
        <p class="muted">{task.stateLabel} · {task.percent.state === 'ok' ? task.percent.value + '%' : task.receivedBytes.toLocaleString() + ' 字节'} {task.speedLabel || ''}</p>
        {#if task.verifyLabel}<p class="muted">{task.verifyLabel}</p>{/if}
        {#if task.error}<p>{task.error}</p>{/if}
        <div class="actions">
          {#if task.state === 'queued' || task.state === 'running'}
            <button class="quiet" disabled={!!busy} on:click={() => act(task, api.pauseDownload)}>暂停</button>
          {:else if task.state === 'paused'}
            <button class="quiet" disabled={!!busy} on:click={() => act(task, api.resumeDownload)}>继续</button>
          {:else if task.state === 'failed' || task.state === 'cancelled'}
            <button class="quiet" disabled={!!busy} on:click={() => act(task, api.retryDownload)}>重试</button>
          {/if}
          {#if cancelId === task.id && pending.includes(task.state)}
            <span>取消后会删除该任务的暂存文件。</span>
            <button class="quiet" disabled={!!busy} on:click={() => act(task, api.cancelDownload)}>确认取消</button>
            <button class="quiet" on:click={() => (cancelId = '')}>返回</button>
          {:else if pending.includes(task.state)}
            <button class="quiet" disabled={!!busy} on:click={() => (cancelId = task.id)}>取消任务</button>
          {/if}
        </div>
      </li>
    {/each}
  </ul>
{/if}

<style>
  ul { display: grid; gap: 8px; margin: 0; padding: 0; list-style: none; }
  li { display: grid; gap: 5px; padding: 12px; overflow-wrap: anywhere; }
  .actions { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
</style>
