<script lang="ts">
  import { onMount } from 'svelte'
  import { api, errText } from '../lib/api'

  let log = ''
  let logError = ''
  let folderMessage = ''
  let loaded = false

  async function load() {
    try {
      log = await api.sessionLog(160)
      logError = ''
    } catch (error) {
      logError = errText(error)
    } finally {
      loaded = true
    }
  }

  async function openFolder() {
    try {
      folderMessage = await api.openFolder('logs')
    } catch (error) {
      folderMessage = errText(error)
    }
  }

  onMount(() => {
    void load()
    const timer = setInterval(load, 2000)
    return () => clearInterval(timer)
  })
</script>

<section class="panel" aria-labelledby="diagnostics-heading">
  <div class="panel-title">
    <h2 id="diagnostics-heading">诊断</h2>
    <button class="quiet" on:click={openFolder}>打开日志目录</button>
  </div>
  {#if folderMessage}<p class="notice" role="status">{folderMessage}</p>{/if}
  <h3 class="notice">会话日志</h3>
  <pre class="mono">{logError || (loaded ? log || '暂无会话日志。' : '正在读取会话日志…')}</pre>
</section>

<style>
  .notice, pre { padding: 8px 16px; }
  pre { max-height: 24rem; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
