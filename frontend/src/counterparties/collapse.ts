import {createCollapse} from '@/accounts/collapse'

// Свернутые контрагенты: до закрытия приложения, переживают перезагрузку данных (окно справочника)
export const useCounterpartyCollapse = createCollapse()
