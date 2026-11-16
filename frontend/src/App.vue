<script setup lang="ts">
import {onMounted} from 'vue'
import StatusBar from '@/components/StatusBar.vue'
import ToolBar from '@/components/ToolBar.vue'
import DialogHost from '@/dialogs/DialogHost.vue'
import {useI18n} from '@/i18n'
import MenuBar from '@/menu/MenuBar.vue'
import {useMainMenu} from '@/menu/mainMenu'
import {useShell} from '@/shell/store'
import {useDatabaseTabs} from '@/tabs/databaseTabs'
import TabPanel from '@/tabs/TabPanel.vue'

const {t} = useI18n()
const menu = useMainMenu()
const shell = useShell()
useDatabaseTabs()

onMounted(() => shell.init())
</script>

<template>
  <div class="app">
    <MenuBar :items="menu" :label="t('menu.label')"/>
    <ToolBar/>
    <TabPanel/>
    <StatusBar/>
    <DialogHost/>
  </div>
</template>

<style scoped>
.app { display: flex; flex-direction: column; height: 100%; }
</style>
