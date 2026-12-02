import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'
import Sidebar from './Sidebar.svelte'
import { visibleNavFor } from '../lib/nav'

afterEach(cleanup)

describe('Sidebar', () => {
  it('分区渲染全局与游戏两组', () => {
    render(Sidebar, { props: { navGroups: visibleNavFor(['mod-injection']) } })
    expect(screen.getByText('全局')).toBeTruthy()
    expect(screen.getByText('游戏')).toBeTruthy()
    expect(screen.getByRole('navigation', { name: '主导航' })).toBeTruthy()
    // 全局 8 项 + 游戏 3 项（dashboard / mods / game-settings）
    expect(screen.getAllByRole('button')).toHaveLength(11)
  })

  it('当前项带 aria-current，其它不带', () => {
    const { container } = render(Sidebar, {
      props: { navGroups: visibleNavFor([]), activeRoute: 'downloads' },
    })
    const current = container.querySelectorAll('[aria-current="page"]')
    expect(current).toHaveLength(1)
    expect(current[0].textContent).toContain('下载')
  })

  it('点击回调带上工作区', async () => {
    const onNavigate = vi.fn()
    render(Sidebar, { props: { navGroups: visibleNavFor([]), onNavigate } })

    await fireEvent.click(screen.getByRole('button', { name: '组件' }))
    expect(onNavigate).toHaveBeenCalledWith('global', 'components')

    await fireEvent.click(screen.getByRole('button', { name: '总览' }))
    expect(onNavigate).toHaveBeenCalledWith('game', 'dashboard')
  })

  it('状态为 null 时不渲染运行指示（不猜）', () => {
    const { container } = render(Sidebar, { props: { navGroups: visibleNavFor([]), status: null } })
    expect(container.querySelector('.foot-row')).toBeNull()
  })

  it('有状态时渲染运行指示与版本号', () => {
    render(Sidebar, {
      props: {
        navGroups: visibleNavFor([]),
        status: { game: true, server: false },
        version: '0.9.5',
      },
    })
    expect(screen.getByText('游戏 运行中')).toBeTruthy()
    expect(screen.getByText('服务端 未运行')).toBeTruthy()
    expect(screen.getByText('v0.9.5')).toBeTruthy()
  })
})
