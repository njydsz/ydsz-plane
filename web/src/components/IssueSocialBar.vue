<script setup lang="ts">
/**
 * IssueSocialBar — 需求/任务/缺陷关注栏（订阅动态通知）。
 */
import { computed, ref } from "vue";

import { issueApi } from "@/api/services/issue";
import { useAuthStore } from "@/stores/auth";
import { useTranslation } from "@/composables/useTranslation";
import { promiseToast } from "@/lib/toast";

const { t } = useTranslation();

const props = defineProps<{
  workspaceId: number;
  projectId: number;
  issueId: number;
  /** 当前用户是否已关注（由父级 Issue.watchers 推导） */
  initialWatching?: boolean;
}>();

const auth = useAuthStore();

const watching = ref(!!props.initialWatching);
const busy = ref(false);

const currentUserId = computed(() => auth.user?.id ?? 0);
const canInteract = computed(() => currentUserId.value > 0 && !busy.value);

async function toggleWatch() {
  if (!canInteract.value) return;
  busy.value = true;
  try {
    if (watching.value) {
      await promiseToast(
        issueApi.unwatch(props.workspaceId, props.projectId, props.issueId),
        { loading: t("issue.socialBar.unwatchLoading"), success: () => t("issue.socialBar.unwatchSuccess"), error: () => t("issue.socialBar.actionFailed") },
      );
      watching.value = false;
    } else {
      await promiseToast(
        issueApi.watch(props.workspaceId, props.projectId, props.issueId),
        { loading: t("issue.socialBar.watchLoading"), success: () => t("issue.socialBar.watchSuccess"), error: () => t("issue.socialBar.actionFailed") },
      );
      watching.value = true;
    }
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <div class="social-bar" :aria-label="t('issue.socialBar.ariaLabel')">
    <!-- 关注 -->
    <button
      class="watch-btn"
      :class="{ 'watch-btn--active': watching }"
      :disabled="!canInteract"
      @click="toggleWatch"
    >
      <span class="watch-icon" aria-hidden="true">👁</span>
      <span>{{ watching ? t("issue.socialBar.watching") : t("issue.socialBar.watch") }}</span>
    </button>
  </div>
</template>

<style scoped>
.social-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  padding: 2px 0;
}

/* ---- 关注 ---- */
.watch-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 10px;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm, 6px);
  background: var(--bg-surface-1);
  color: var(--txt-secondary);
  font-size: 12px;
  cursor: pointer;
  transition: all 0.15s;
}
.watch-btn:hover:not(:disabled) {
  border-color: var(--brand-300);
  color: var(--brand-600);
}
.watch-btn--active {
  border-color: var(--brand-400);
  background: var(--brand-50);
  color: var(--brand-600);
}
.watch-btn:disabled {
  cursor: not-allowed;
  opacity: 0.6;
}
.watch-icon {
  font-size: 12px;
}
</style>
