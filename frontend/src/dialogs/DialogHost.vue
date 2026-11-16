<script setup lang="ts">
import AboutDialog from './AboutDialog.vue'
import CreateDatabaseDialog from './CreateDatabaseDialog.vue'
import MessageDialog from './MessageDialog.vue'
import SettingsDialog from './SettingsDialog.vue'
import {useDialogs} from './store'

const {message, aboutOpen, createDbOpen, settingsOpen, closeMessage, closeAbout, closeCreateDatabase, closeSettings} = useDialogs()
</script>

<template>
  <AboutDialog v-if="aboutOpen" @close="closeAbout"/>
  <CreateDatabaseDialog v-if="createDbOpen" @close="closeCreateDatabase"/>
  <SettingsDialog v-if="settingsOpen" @close="closeSettings"/>
  <MessageDialog v-if="message" :title="message.title" :text="message.text" @close="closeMessage"/>
</template>
