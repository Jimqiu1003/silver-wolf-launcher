import { cleanup, render, screen } from '@testing-library/svelte'
import { afterEach, describe, expect, it } from 'vitest'
import Topbar from './Topbar.svelte'

afterEach(cleanup)

describe('Topbar', () => {
  it('渲染页面标题', () => {
    const { container } = render(Topbar, { props: { title: '总览' } })
    // 总览的一级标题由游戏封面提供。
    expect(container.querySelector('.title')?.textContent).toBe('总览')
  })

  it('次级页面共用一个一级标题，任务中心可用键盘定位', async () => {
    const page = render(Topbar, { props: { activeRoute: 'mods', title: 'MOD 管理', subtitle:'绝区零' } })
    expect(screen.getByRole('heading', { level:1, name:'MOD 管理' })).toBeTruthy()
    expect(screen.getByText('绝区零')).toBeTruthy()
    await page.rerender({activeRoute:'tasks',title:'任务中心'})
    expect(screen.getByRole('heading',{level:1}).id).toBe('task-center-heading')
    await page.rerender({activeRoute:'dashboard',title:'总览'})
    expect(screen.queryByRole('heading',{level:1})).toBeNull()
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
