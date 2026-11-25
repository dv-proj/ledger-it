import {createCollapse} from '@/accounts/collapse'

// Свернутые продажи (по id): живут до закрытия приложения, переживают перезагрузку данных и переключение вкладок
export const useSalesCollapse = createCollapse()
