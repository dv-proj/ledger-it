import {computed} from 'vue'
import {type Command, enumCommandId, useCommands} from '@/commands'
import {ENUM_CODES} from '@/enums/codes'
import {useI18n} from '@/i18n'
import {WINDOW_ICONS} from '@/icons/windows'
import {useShell} from '@/shell/store'
import type {MenuItem, MenuNode} from './types'

const THEME_COMMANDS = ['theme.system', 'theme.light', 'theme.dark'] as const

// Дерево главного меню; подписи пересчитываются при смене языка
export function useMainMenu() {
  const {t, language, languages, languageName} = useI18n()
  const shell = useShell()
  const cmd = useCommands()

  const fromCommand = (c: Command): MenuItem => ({
    id: c.id,
    label: t(c.labelKey),
    enabled: c.enabled.value,
    run: c.run,
  })
  // В меню справочников, операций и отчетов пункт показывает иконку команды (ту же, что в заголовке её окна)
  const withIcon = (c: Command): MenuItem => ({...fromCommand(c), icon: c.icon})

  return computed<MenuNode[]>(() => [
    {
      id: 'file',
      label: t('menu.file'),
      children: [
        // Открыть БД: выбор файла и до 10 ранее открытых БД
        {
          id: 'db.open.group',
          label: t('menu.file.open_db'),
          children: [
            {...fromCommand(cmd['db.open']), label: t('menu.file.open_db.choose')},
            ...(shell.recentDbs.value.length ? [{id: 'sep.recent', separator: true} as const] : []),
            ...shell.recentDbs.value.map((path, i) => ({
              id: `db.recent.${i}`,
              label: path,
              checked: path === shell.dbPath.value,
              run: () => shell.openRecentDatabase(path),
            })),
          ],
        },
        fromCommand(cmd['db.create']),
        fromCommand(cmd['db.close']),
        {id: 'sep1', separator: true},
        {
          id: 'settings',
          label: t('menu.file.settings'),
          children: [
            {
              id: 'language',
              label: t('menu.file.settings.language'),
              children: languages.map((lang) => ({
                id: `lang.${lang}`,
                label: languageName(lang),
                checked: language.value === lang,
                run: () => shell.setLanguage(lang),
              })),
            },
            {
              id: 'theme',
              label: t('menu.file.settings.theme'),
              children: THEME_COMMANDS.map((id) => ({...fromCommand(cmd[id]), checked: shell.theme.value === id.slice('theme.'.length)})),
            },
            {...fromCommand(cmd['db.wal']), kind: 'checkbox', checked: shell.wal.value},
            fromCommand(cmd['db.params']),
          ],
        },
        {id: 'sep2', separator: true},
        fromCommand(cmd['app.exit']),
      ],
    },
    {
      id: 'references',
      label: t('menu.references'),
      children: [
        withIcon(cmd['currencies.open']),
        withIcon(cmd['rates.open']),
        {id: 'sep.references', separator: true},
        withIcon(cmd['items.open']),
        withIcon(cmd['units.open']),
        withIcon(cmd['locations.open']),
        withIcon(cmd['itemLots.open']),
        {id: 'sep.references.salary', separator: true},
        withIcon(cmd['salaryAccounts.open']),
        {id: 'sep.references.analytics', separator: true},
        withIcon(cmd['analytics.open']),
        withIcon(cmd['analyticValues.open']),
        withIcon(cmd['analyticSets.open']),
        {id: 'sep.references.enums', separator: true},
        // Перечисления: по пункту на перечисление, все открывают одно общее окно
        {id: 'enums', label: t('menu.references.enums'), icon: WINDOW_ICONS.enums, children: ENUM_CODES.map((code) => withIcon(cmd[enumCommandId(code)]))},
      ],
    },
    {id: 'operations', label: t('menu.operations'), children: [withIcon(cmd['batches.open']), withIcon(cmd['exchanges.open']), withIcon(cmd['accountMovement.open']), withIcon(cmd['invent.open']), withIcon(cmd['purch.open']), withIcon(cmd['sales.open']), withIcon(cmd['contracts.open']), withIcon(cmd['periodClose.open']), {id: 'sep.operations.recount', separator: true}, withIcon(cmd['recount.balances.open']), withIcon(cmd['recount.stocks.open'])]},
    {id: 'reports', label: t('menu.reports'), children: [withIcon(cmd['itemStocks.open']), withIcon(cmd['accountActivity.open']), withIcon(cmd['trialBalance.open']), withIcon(cmd['incomeExpense.open']), withIcon(cmd['contractOperations.open'])]},
    {id: 'help', label: t('menu.help'), children: [fromCommand(cmd['app.about'])]},
  ])
}
