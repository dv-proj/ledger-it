import {createCollapse} from '@/accounts/collapse'

// Свернутые закупки (по id): живут до закрытия приложения, переживают перезагрузку данных и переключение вкладок
export const usePurchCollapse = createCollapse()
