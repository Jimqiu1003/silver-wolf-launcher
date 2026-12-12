import type { State } from './types'
import { startGate } from './session'

export type Issue = { detail: string; target: string; action: string }

export function launchPlan(s: State) {
  const issues: Issue[] = []
  const { client, server, chain, ports, running } = s
  if (!client.ready) issues.push({ detail: client.note || '请检查客户端目录', target: 'gamePath', action: '检查客户端' })
  if (!server.ready) issues.push({ detail: server.note || '请检查服务端目录', target: 'serverPath', action: '检查服务端' })
  if (s.serverRun.mismatch) issues.push({ detail: s.serverRun.message || '运行中的服务端与选择的目录不同', target: 'server', action: '查看服务端' })
  if (ports.mismatch) issues.push({ detail: ports.mismatchMsg || '服务端端口不一致', target: 'httpPort', action: '核对端口' })
  if (ports.ownerMsg) issues.push({ detail: ports.ownerMsg, target: 'server', action: '查看服务端' })
  if (client.ready && server.ready && !s.compatible) issues.push({
    detail: s.declared && client.version ? '版本不一致 · ' + s.compatMsg : '缺少版本信息，无法判断兼容性',
    target: 'server', action: '查看版本',
  })
  if (!chain.ready) issues.push({ detail: chain.problem || '私服环境未就绪', target: 'paths', action: '检查路径' })
  const gate = startGate({ session: running.session, sessionPhase: running.sessionPhase, game: running.game,
    blockers: issues.map(i => i.detail) })
  const officialIssue = s.officialIssue ?? ''
  const occupied = running.session || running.game || running.sessionPhase === 'unknown'
  return {
    issues, officialIssue, occupied, gate,
    official: gate.official && !officialIssue,
    canStop: running.server && !occupied && !s.serverRun.mismatch,
  }
}
