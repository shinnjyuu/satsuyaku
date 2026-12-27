import { Fragment, useEffect, useState, type FormEvent } from 'react'
import { message, type AdminAPI, type User } from './api'

interface Props {
  api: AdminAPI
  users: User[]
  refresh: () => Promise<void>
}

export function Users({ api, users, refresh }: Props) {
  const [editing, setEditing] = useState<number | 'new' | null>(null)
  const [confirm, setConfirm] = useState<number | null>(null)
  const [pending, setPending] = useState(false)
  const [notice, setNotice] = useState('')

  useEffect(() => {
    if (!notice) return
    const timer = setTimeout(() => setNotice(''), 3200)
    return () => clearTimeout(timer)
  }, [notice])

  useEffect(() => {
    if (!confirm) return
    const timer = setTimeout(() => setConfirm(null), 3000)
    return () => clearTimeout(timer)
  }, [confirm])

  function toggle(row: number | 'new') {
    setEditing(editing === row ? null : row)
    setConfirm(null)
  }

  async function change(action: () => Promise<unknown>, success: string) {
    if (pending) return
    setPending(true)
    setConfirm(null)
    setNotice('')
    try {
      await action()
      setEditing(null)
      setNotice(success)
      await refresh()
    } catch (error) {
      setNotice(message(error))
    } finally {
      setPending(false)
    }
  }

  function remove(user: User) {
    if (confirm !== user.id) return setConfirm(user.id)
    change(() => api.remove(user.id), `已删除 ${user.username} 及其翻译记录`)
  }

  function submit(event: FormEvent<HTMLFormElement>, user?: User) {
    event.preventDefault()
    const fields = new FormData(event.currentTarget)
    const password = String(fields.get('password'))
    if (user) {
      change(() => api.reset(user.id, password), `${user.username} 的密码已重置`)
    } else {
      const name = String(fields.get('username')).trim()
      change(() => api.create(name, password), `已创建 ${name} · 可在 APP 中用该账号登录`)
    }
  }

  function editor(user?: User) {
    return <tr className="inrow">
      {!user && <td className="m new">NEW</td>}
      <td colSpan={user ? 5 : 4}>
        <form className="cell" onSubmit={event => submit(event, user)}>
          {user ? <span className="reset">为 {user.username} 设置新密码</span> :
            <input autoFocus name="username" aria-label="用户名" placeholder="用户名" autoComplete="off" />}
          <input name="password" autoFocus={!!user} autoComplete="new-password" type="password"
            aria-label={user ? '新密码' : '初始密码'} placeholder={user ? '新密码（≥ 6 位）' : '初始密码（≥ 6 位）'} />
          <span className="grow" />
          <button className="cbtn solid" disabled={pending}>{user ? '确认' : '创建'}</button>
          <button type="button" className="cbtn text" disabled={pending} onClick={() => setEditing(null)}>取消</button>
        </form>
      </td>
    </tr>
  }

  return <section className="c-sec">
    <div className="c-sh">
      <div className="t"><span className="n">02</span>
        <div><h3>用户</h3><p>不开放注册，仅管理员可创建账号 · 密码以 bcrypt 存储</p></div>
      </div>
      <button className="cbtn" disabled={pending} onClick={() => toggle('new')}>
        <svg className="ico" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14M5 12h14" /></svg>
        新增用户
      </button>
    </div>
    <table>
      <thead><tr>
        <th>ID</th><th>用户名</th><th>创建于</th><th className="num">翻译次数</th><th aria-label="操作" />
      </tr></thead>
      <tbody>
        {editing === 'new' && editor()}
        {users.map(user => <Fragment key={user.id}>
          <tr>
            <td className="m">{String(user.id).padStart(3, '0')}</td>
            <td>{user.username}</td>
            <td className="m">{user.created_at}</td>
            <td className="num">{user.translation_count}</td>
            <td className="a">
              <span className={editing === user.id || confirm === user.id ? 'acts keep' : 'acts'}>
                <button className="cbtn text" disabled={pending} onClick={() => toggle(user.id)}>重置密码</button>
                <button className={confirm === user.id ? 'cbtn solid' : 'cbtn text'} disabled={pending}
                  onClick={() => remove(user)}>{confirm === user.id ? '确认删除' : '删除'}</button>
              </span>
            </td>
          </tr>
          {editing === user.id && editor(user)}
        </Fragment>)}
      </tbody>
    </table>
    <div className="c-msg" role="status">{notice}</div>
  </section>
}
