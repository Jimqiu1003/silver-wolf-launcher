import { cleanup, render } from '@testing-library/svelte'
import { afterEach, describe, expect, it } from 'vitest'
import NavIcon, { ICON_PATHS } from './NavIcon.svelte'
import { ALL_NAV } from '../lib/nav'

afterEach(cleanup)

describe('NavIcon', () => {
  it('所有侧栏导航项都有专属图标（不是回落方块）', () => {
    for (const item of ALL_NAV.filter((item) => !item.topbar)) {
      expect(ICON_PATHS[item.id], `缺少图标：${item.id}`).toBeDefined()
      expect(ICON_PATHS[item.id]).not.toEqual(ICON_PATHS.fallback)
    }
  })

  it('渲染内联 SVG，装饰性图标对读屏隐藏', () => {
    const { container } = render(NavIcon, { props: { name: 'library' } })
    const svg = container.querySelector('svg')
    expect(svg).toBeTruthy()
    expect(svg?.getAttribute('aria-hidden')).toBe('true')
    expect(svg?.querySelectorAll('path')).toHaveLength(ICON_PATHS.library.length)
  })

  it('未知名字回落成方块，不留空白', () => {
    const { container } = render(NavIcon, { props: { name: 'no-such-icon' } })
    expect(container.querySelectorAll('path')).toHaveLength(1)
  })

  it('尺寸可配置', () => {
    const { container } = render(NavIcon, { props: { name: 'mods', size: 24 } })
    expect(container.querySelector('svg')?.getAttribute('width')).toBe('24')
  })
})
