import { Select, type SelectProps } from 'antd'
import { useDictStore } from '../../../stores/dict'

export default function ExpenseTypeSelect(props: Omit<SelectProps, 'options'>) {
  const dictionary = useDictStore(s => s.dicts.find(d => d.code === 'EXPENSE_TYPE'))
  const options = dictionary?.status === 1 ? useDictStore.getState().options(dictionary.code) : []
  return <Select allowClear showSearch optionFilterProp="label" options={options} {...props} />
}
