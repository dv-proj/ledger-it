import {computed} from 'vue'
import {type Command, useCommands} from '@/commands'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import type {MenuItem, MenuNode} from './types'

const THEME_COMMANDS = ['theme.system', 'theme.light', 'theme.dark'] as const

// Дерево главного меню; подписи пересчитываются при смене языка
export function useMainMenu() {
  const {t, language, languages} = useI18n()
  const shell = useShell()
  const cmd = useCommands()

  const fromCommand = (c: Command): MenuItem => ({
    id: c.id,
    label: t(c.labelKey),
    enabled: c.enabled.value,
    run: c.run,
  })

  return computed<MenuNode[]>(() => [
    {
      id: 'file',
      label: t('menu.file'),
      children: [
        fromCommand(cmd['db.open']),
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
                label: lang.toUpperCase(),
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
        fromCommand(cmd['currencies.open']),
        fromCommand(cmd['counterparties.open']),
        fromCommand(cmd['rates.open']),
        {id: 'sep.references', separator: true},
        fromCommand(cmd['items.open']),
        fromCommand(cmd['units.open']),
        fromCommand(cmd['locations.open']),
        {id: 'sep.references.salary', separator: true},
        fromCommand(cmd['salaryAccounts.open']),
      ],
    },
    {id: 'operations', label: t('menu.operations'), children: [fromCommand(cmd['batches.open']), fromCommand(cmd['exchanges.open']), fromCommand(cmd['invent.open']), fromCommand(cmd['purch.open']), fromCommand(cmd['sales.open']), fromCommand(cmd['contracts.open'])]},
    {id: 'reports', label: t('menu.reports'), children: [fromCommand(cmd['itemStocks.open'])]},
    fromCommand(cmd['app.about']),
  ])
}
