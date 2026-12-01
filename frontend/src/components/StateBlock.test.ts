import { render, screen, fireEvent, cleanup } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'
import StateBlock from './StateBlock.svelte'

afterEach(cleanup)

// 六态是 IA 的硬要求。少一种，页面就会用别的方式表达，全站就不一致了。

describe('StateBlock 六态', () => {
  it('ready 渲染插槽内容，不渲染状态块', () => {
    const { container } = render(StateBlock, { props: { state: 'ready' } })
    expect(container.querySelector('.state-block')).toBeNull()
  })

  it('loading 显示加载中并带进度语义', () => {
    render(StateBlock, { props: { state: 'loading' } })
    expect(screen.getByText('加载中')).toBeTruthy()
    expect(screen.getByRole('status')).toBeTruthy()
  })

  it('empty 显示空态标题', () => {
    render(StateBlock, { props: { state: 'empty', title: '还没有 MOD' } })
    expect(screen.getByText('还没有 MOD')).toBeTruthy()
  })

  it('error 用 alert 角色，并原样展示后端消息', () => {
    render(StateBlock, {
      props: { state: 'error', message: '探测失败: 权限不足' },
    })
    const el = screen.getByRole('alert')
    expect(el).toBeTruthy()
    expect(screen.getByText('探测失败: 权限不足')).toBeTruthy()
  })

  it('unavailable 与 error 必须区分开', () => {
    const { container } = render(StateBlock, { props: { state: 'unavailable' } })
    const block = container.querySelector('.state-block')
    expect(block?.getAttribute('data-state')).toBe('unavailable')
    // 不可用是警告色，不是错误色
    expect(block?.className).not.toContain('error')
  })

  it('unknown 有独立表现，不被当成正常', () => {
    const { container } = render(StateBlock, {
      props: { state: 'unknown', message: '无法读取会话状态' },
    })
    const block = container.querySelector('.state-block')
    expect(block?.getAttribute('data-state')).toBe('unknown')
    expect(screen.getByText('无法读取会话状态')).toBeTruthy()
  })

  it('partial 表示部分可用', () => {
    render(StateBlock, {
      props: { state: 'partial', message: '组件可读，日志不可用' },
    })
    expect(screen.getByText('部分内容不可用')).toBeTruthy()
  })

  it('未知状态默认给文案，不出现空白区块', () => {
    for (const s of ['loading', 'empty', 'error', 'unavailable', 'partial', 'unknown'] as const) {
      cleanup()
      render(StateBlock, { props: { state: s } })
      const el = document.querySelector('.state-block .title')
      expect(el?.textContent?.trim()).toBeTruthy()
    }
  })
})

describe('StateBlock 操作', () => {
  it('有 actionLabel 与回调时渲染按钮并触发', async () => {
    const onAction = vi.fn()
    render(StateBlock, {
      props: { state: 'error', message: '读取失败', actionLabel: '重试', onAction },
    })
    const btn = screen.getByRole('button', { name: '重试' })
    await fireEvent.click(btn)
    expect(onAction).toHaveBeenCalledTimes(1)
  })

  it('只有文案没有回调时不渲染按钮', () => {
    render(StateBlock, { props: { state: 'error', actionLabel: '重试' } })
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('ready 态不渲染操作按钮', () => {
    render(StateBlock, {
      props: { state: 'ready', actionLabel: '重试', onAction: () => {} },
    })
    expect(screen.queryByRole('button')).toBeNull()
  })
})
