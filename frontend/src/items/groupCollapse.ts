import {createCollapse} from '@/accounts/collapse'

// Свернутые группы номенклатуры: до закрытия приложения, переживают перезагрузку данных
export const useItemGroupCollapse = createCollapse()
