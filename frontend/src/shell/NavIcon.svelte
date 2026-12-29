<script lang="ts" context="module">
  // 极简线性图标：全部手写 path，24×24 网格，不引入图标库。
  //
  // 为什么不装图标库：13 个图标换来一份依赖 + 打包体积 + 与设计系统不一致的
  // stroke 粗细，不划算（§8.9）。这里每条 path 都可读、可改，且统一
  // 1.6 描边、圆角端点，跟令牌里的圆角与字重是一套语言。
  //
  // 未知名字回落到一个方块，而不是渲染空白：
  // 导航里出现空白图标位比出现一个不精确的图标更糟。
  export const ICON_PATHS: Record<string, string[]> = {
    // 游戏库：四宫格
    library: ['M4 4.5h6v6H4z', 'M14 4.5h6v6h-6z', 'M4 13.5h6v6H4z', 'M14 13.5h6v6h-6z'],
    search: ['M17 10.5a6.5 6.5 0 1 1-13 0 6.5 6.5 0 1 1 13 0z','M15.5 15.5 21 21'],
    // 下载：下箭头 + 承托
    downloads: ['M12 3.5v10', 'M8 9.5l4 4 4-4', 'M4 17.5h16', 'M4 17.5v3h16v-3'],
    // 更新：循环箭头
    updates: ['M20 12a8 8 0 1 1-2.6-5.9', 'M20.2 4.2v4h-4'],
    // 活动：脉冲折线
    activity: ['M3 12.5h4l2.5-6.5 4 12 2.5-5.5H21'],
    // 日志：文档 + 文本行
    logs: ['M6 3.5h8l4 4v13H6z', 'M14 3.5v4h4', 'M9 12h6', 'M9 15.5h6'],
    // 设置：滑杆
    settings: [
      'M4 8.5h16',
      'M4 15.5h16',
      'M8.5 8.5a2 2 0 1 0 4 0 2 2 0 0 0-4 0z',
      'M12.5 15.5a2 2 0 1 0 4 0 2 2 0 0 0-4 0z',
    ],
    // 资源中心：叠层
    resources: ['M12 3.5l8 4.2-8 4.3-8-4.3z', 'M4 12.2l8 4.3 8-4.3', 'M4 16.2l8 4.3 8-4.3'],
    // 包：立方体
    packages: ['M12 3.5l8 4v9l-8 4-8-4v-9z', 'M4 7.5l8 4 8-4', 'M12 11.5v9'],
    // 总览：屋顶 + 屋身
    dashboard: ['M4 11l8-7 8 7', 'M6.5 9.5V20h11V9.5'],
    // 配置：人像
    profiles: [
      'M12 12.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7z',
      'M5 20.5c0-3.6 3.1-5.8 7-5.8s7 2.2 7 5.8',
    ],
    // MOD：开关
    mods: [
      'M8.5 7.5h7a4.5 4.5 0 0 1 0 9h-7a4.5 4.5 0 0 1 0-9z',
      'M8.5 12a2.2 2.2 0 1 0 4.4 0 2.2 2.2 0 0 0-4.4 0z',
    ],
    // 服务端：机架
    server: ['M4 6h16v5H4z', 'M4 13h16v5H4z', 'M7.5 8.5h1.2', 'M7.5 15.5h1.2'],
    // 游戏设置：推子
    'game-settings': ['M4 8.5h16', 'M4 15.5h16', 'M9 8.5a2 2 0 1 0 4 0 2 2 0 0 0-4 0z', 'M13 15.5a2 2 0 1 0 4 0 2 2 0 0 0-4 0z'],
    photo: ['M3 5h18v14H3z','M3 16l5-6 4 5 3-3 6 6','M16 8h.5'],
    prev: ['M15 5l-7 7 7 7'], next:['M9 5l7 7-7 7'],
    close: ['M6 6l12 12','M6 18L18 6'], check:['M4 12l5 5L20 6'],
    folder:['M3 6h7l2 2h9v11H3z','M3 10h18'],
    fallback: ['M6 6h12v12H6z'],
  }
</script>

<script lang="ts">
  export let name: string
  export let size = 18

  $: paths = ICON_PATHS[name] ?? ICON_PATHS.fallback
</script>

<svg
  class="nav-icon"
  width={size}
  height={size}
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width="1.6"
  stroke-linecap="round"
  stroke-linejoin="round"
  aria-hidden="true"
  focusable="false"
>
  {#each paths as d}
    <path {d} />
  {/each}
</svg>

<style>
  .nav-icon {
    flex: none;
    display: block;
  }
</style>
