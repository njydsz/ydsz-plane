<template>
  <div class="space-y-6">
    <div>
      <h1 class="text-2xl font-bold tracking-tight">{{ t("view.profile.title") }}</h1>
      <p class="text-sm text-muted-foreground mt-1">
        {{ t("view.profile.desc") }}
      </p>
    </div>

    <div class="rounded-lg border p-4 space-y-4">
      <div class="flex items-center gap-4">
        <div class="h-16 w-16 rounded-full bg-primary/10 flex items-center justify-center text-xl font-bold text-primary">
          {{ initials }}
        </div>
        <div>
          <p class="font-semibold">{{ displayName }}</p>
          <p class="text-sm text-muted-foreground">{{ email }}</p>
        </div>
      </div>
      <div v-if="workspace" class="text-sm">
        <span class="text-muted-foreground">{{ t("view.profile.currentWorkspace") }}</span>
        <span class="font-medium">{{ workspace }}</span>
      </div>
    </div>

    <div class="rounded-lg border p-4">
      <p class="text-sm text-muted-foreground">
        {{ t("view.profile.editPending") }}
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from "vue";

import { useTranslation } from "@/composables/useTranslation";

const { t } = useTranslation();

const displayName = ref("");
const email = ref("");
const workspace = ref("");

const initials = computed(() => {
  const name = displayName.value || email.value || "?";
  return name.charAt(0).toUpperCase();
});

onMounted(async () => {
  try {
    const res = await fetch("/api/v1/me", { credentials: "include" });
    if (res.ok) {
      const data = await res.json();
      displayName.value = data.display_name || data.name || "";
      email.value = data.email || "";
      workspace.value = data.workspace?.name || "";
    }
  } catch {
    // 未登录时忽略
  }
});
</script>
