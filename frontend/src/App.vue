<template>
  <div class="app-shell">
    <TopBar />
    <div class="app-body">
      <Sidebar v-show="!store.state.sidebarCollapsed" />
      <main class="workspace">
        <TabBar v-if="store.state.tabs.length" />
        <div class="workspace-content">
          <KeepAlive :max="24">
            <component :is="componentFor(activeTab.type)" v-if="activeTab" :key="activeTab.key" :tab="activeTab" />
          </KeepAlive>
          <WelcomeView v-if="!activeTab" />
        </div>
      </main>
    </div>
    <StatusBar />
    <ConnectionDialog />
    <TableDialog />
    <DdlPreviewDialog />
    <QuickSqlDrawer />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import * as store from '@/stores/app'
import { errorMessage } from '@/api/http'
import type { TabType } from '@/types'
import TopBar from '@/components/TopBar.vue'
import Sidebar from '@/components/Sidebar.vue'
import TabBar from '@/components/TabBar.vue'
import StatusBar from '@/components/StatusBar.vue'
import WelcomeView from '@/components/WelcomeView.vue'
import SqlTab from '@/components/SqlTab.vue'
import DataTab from '@/components/DataTab.vue'
import StructureTab from '@/components/StructureTab.vue'
import DatabaseInfoTab from '@/components/DatabaseInfoTab.vue'
import RedisConsoleTab from '@/components/RedisConsoleTab.vue'
import RedisKeyTab from '@/components/RedisKeyTab.vue'
import ConnectionDialog from '@/components/ConnectionDialog.vue'
import TableDialog from '@/components/TableDialog.vue'
import DdlPreviewDialog from '@/components/DdlPreviewDialog.vue'
import QuickSqlDrawer from '@/components/QuickSqlDrawer.vue'

const activeTab = computed(() => store.activeTab.value)

const componentMap: Record<TabType, unknown> = {
  sql: SqlTab,
  data: DataTab,
  structure: StructureTab,
  dbinfo: DatabaseInfoTab,
  redis: RedisConsoleTab,
  rediskey: RedisKeyTab,
}
function componentFor(type: TabType) {
  return componentMap[type]
}

onMounted(async () => {
  try {
    await store.initApp()
  } catch (e) {
    ElMessage.error(errorMessage(e))
    store.state.ready = true
  }
})
</script>

<style scoped>
.app-shell {
  display: flex;
  flex-direction: column;
  height: 100%;
  background: var(--bg);
  color: var(--text);
}
.app-body {
  flex: 1;
  display: flex;
  min-height: 0;
}
.workspace {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-width: 0;
  background: var(--panel);
}
.workspace-content {
  flex: 1;
  min-height: 0;
  position: relative;
  background: var(--panel);
}
</style>
