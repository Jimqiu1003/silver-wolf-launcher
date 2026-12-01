import { cleanup, render, screen } from '@testing-library/svelte'
import { afterEach, describe, expect, it } from 'vitest'
import Topbar from './Topbar.svelte'

afterEach(cleanup)

describe('Topbar', () => {
  it('渲染页面标题', () => {
    const { container } = render(Topbar, { props: { title: '总览' } })
    // 顶栏标题是位置指示，不是 h1：页面自己拥有 h1（见组件内注释）
    expect(container.querySelector('.title')?.textContent).toBe('总览')
  })

  it('有副标题时一起渲染', () => {
    render(Topbar, { props: { title: '服务端', subtitle: '版本与运行配置' } })
    expect(screen.getByText('服务端')).toBeTruthy()
    expect(screen.getByText('版本与运行配置')).toBeTruthy()
  })

  it('没有副标题时不渲染空段落', () => {
    const { container } = render(Topbar, { props: { title: '总览' } })
    expect(container.querySelector('.subtitle')).toBeNull()
  })

  it('右侧插槽容器始终存在（留给通知与搜索）', () => {
    const { container } = render(Topbar, { props: { title: '总览' } })
    expect(container.querySelector('header')).toBeTruthy()
    expect(container.querySelector('.right')).toBeTruthy()
  })
})
