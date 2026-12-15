import { useEffect, useState } from 'react'
import { Select } from 'antd'
import { listUserOptions } from '../../../services/system'
import type { UserOption } from '../../../types'

interface Props {
  value?: number
  onChange?: (value?: number) => void
  userId?: number
  disabled?: boolean
}

export default function SupervisorSelect({ value, onChange, userId, disabled }: Props) {
  const [keyword, setKeyword] = useState('')
  const [results, setResults] = useState<UserOption[]>([])
  const [selected, setSelected] = useState<UserOption>()
  const [loading, setLoading] = useState(false)
  useEffect(() => {
    if (disabled) return
    let active = true
    const timer = setTimeout(() => {
      setLoading(true)
      listUserOptions(50, keyword)
        .then(({ list }) => { if (active) setResults(list || []) })
        .catch(() => { if (active) setResults([]) })
        .finally(() => { if (active) setLoading(false) })
    }, 200)
    return () => { active = false; clearTimeout(timer) }
  }, [keyword, disabled])
  const options = results.filter(user => user.id !== userId)
  if (selected && selected.id === value && !options.some(user => user.id === value)) options.push(selected)
  const items = options.map(user => ({ value: user.id, label: user.nickname ? `${user.nickname}（${user.username}）` : user.username }))
  if (value && !items.some(item => item.value === value)) items.push({ value, label: `用户 #${value}` })
  return <Select allowClear showSearch filterOption={false} disabled={disabled}
    placeholder={disabled ? '请先关联系统账号' : '搜索主管姓名或账号'}
    value={value || undefined} loading={loading} options={items} onSearch={setKeyword}
    onChange={id => { setSelected(results.find(user => user.id === id)); onChange?.(id); setKeyword('') }} />
}
