import { Fragment, useEffect, useState, type FormEvent } from 'react'
import { message, type AdminAPI, type User } from './api'
import { useI18n } from './i18n'

type Success = { action: 'created' | 'changed' | 'deleted', username: string }

interface Props {
  api: AdminAPI
  users: User[]
  refresh: () => Promise<void>
}

export function Users({ api, users, refresh }: Props) {
  const { t: { users: labels, admin }, locale } = useI18n()
  const [editing, setEditing] = useState<number | 'new' | null>(null)
  const [confirm, setConfirm] = useState<number | null>(null)
  const [pending, setPending] = useState(false)
  const [notice, setNotice] = useState<Success | { error: unknown }>()

  useEffect(() => {
    if (!notice) return
    const timer = setTimeout(() => setNotice(undefined), 3200)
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

  async function change(action: () => Promise<unknown>, success: Success) {
    if (pending) return
    setPending(true)
    setConfirm(null)
    setNotice(undefined)
    try {
      await action()
      setEditing(null)
      setNotice(success)
      await refresh()
    } catch (error) {
      setNotice({ error })
    } finally {
      setPending(false)
    }
  }

  function remove(user: User) {
    if (confirm !== user.id) return setConfirm(user.id)
    change(() => api.remove(user.id), { action: 'deleted', username: user.username })
  }

  function submit(event: FormEvent<HTMLFormElement>, user?: User) {
    event.preventDefault()
    const fields = new FormData(event.currentTarget)
    const password = String(fields.get('password'))
    if (user) {
      change(() => api.reset(user.id, password), { action: 'changed', username: user.username })
    } else {
      const name = String(fields.get('username')).trim()
      change(() => api.create(name, password), { action: 'created', username: name })
    }
  }

  function editor(user?: User) {
    return <tr className="inrow">
      {!user && <td className="m new">{labels.new}</td>}
      <td colSpan={user ? 5 : 4}>
        <form className="cell" onSubmit={event => submit(event, user)}>
          {user ? <span className="reset">{labels.newFor(user.username)}</span> :
            <input autoFocus name="username" aria-label={labels.username} placeholder={labels.username} autoComplete="off" />}
          <input name="password" autoFocus={!!user} autoComplete="new-password" type="password"
            aria-label={user ? labels.newLabel : labels.initialLabel} placeholder={user ? labels.newPassword : labels.initialPassword} />
          <span className="grow" />
          <button className="cbtn solid" disabled={pending}>{user ? labels.confirm : labels.create}</button>
          <button type="button" className="cbtn text" disabled={pending} onClick={() => setEditing(null)}>{admin.cancel}</button>
        </form>
      </td>
    </tr>
  }

  return <section className="c-sec">
    <div className="c-sh">
      <div className="t"><span className="n">02</span>
        <h3>{labels.title}</h3>
      </div>
      <button className="cbtn" disabled={pending} onClick={() => toggle('new')}>
        <svg className="ico" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14M5 12h14" /></svg>
        {labels.add}
      </button>
    </div>
    <table>
      <thead><tr>
        <th scope="col">ID</th>
        <th scope="col">{admin.username}</th>
        <th scope="col">{labels.createdAt}</th>
        <th scope="col" className="num">{admin.translations}</th>
        <th scope="col" aria-label={labels.actions} />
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
                <button className="cbtn text" disabled={pending} onClick={() => toggle(user.id)}>{labels.reset}</button>
                <button className={confirm === user.id ? 'cbtn solid' : 'cbtn text'} disabled={pending}
                  onClick={() => remove(user)}>{confirm === user.id ? labels.confirmDelete : labels.remove}</button>
              </span>
            </td>
          </tr>
          {editing === user.id && editor(user)}
        </Fragment>)}
      </tbody>
    </table>
    <div className="c-msg" role="status">
      {notice && ('error' in notice ? message(notice.error, locale) : labels[notice.action](notice.username))}
    </div>
  </section>
}
