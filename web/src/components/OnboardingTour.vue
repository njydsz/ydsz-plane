<script setup lang="ts">
/**
 * OnboardingTour — 新用户引导流程（工作空间创建后触发）。
 *
 * 步骤:
 *   1. 欢迎 + 创建第一个项目
 *   2. 在需求/任务/缺陷板中创建第一个需求/任务/缺陷
 *   3. 邀请团队成员（可选）
 *   4. 完成引导
 *
 * 特性:
 *   - 步骤指示器 + 跳过按钮
 *   - 持久化完成进度（localStorage，跨会话安全）
 *   - 不侵入式：用户随时可跳过，无强制操作
 *   - 首次进入与后续进入均可展示
 */
import { computed, ref } from "vue";
import AppButton from "./AppButton.vue";
import DynamicIcon from "./DynamicIcon.vue";
import { useTranslation } from "@/composables/useTranslation";

const props = defineProps<{
  workspaceId: string;
  workspaceName?: string;
}>();

const emit = defineEmits<{
  close: [];
  createProject: [];
}>();

/* ---- 步骤 ---- */
interface Step {
  title: string;
  subtitle: string;
  icon: string;
  action?: string;
}

const { t } = useTranslation();

const steps = computed<Step[]>(() => [
  {
    title: t("onboardingTour.welcomeTitle", {
      name: props.workspaceName || t("onboardingTour.defaultWorkspaceName"),
    }),
    subtitle: t("onboardingTour.welcomeSubtitle"),
    icon: "🎉",
    action: t("onboardingTour.startAction"),
  },
  {
    title: t("onboardingTour.step1Title"),
    subtitle: t("onboardingTour.step1Subtitle"),
    icon: "📁",
    action: t("onboardingTour.createProjectAction"),
  },
  {
    title: t("onboardingTour.step2Title"),
    subtitle: t("onboardingTour.step2Subtitle"),
    icon: "📋",
    action: t("onboardingTour.learnBoardAction"),
  },
  {
    title: t("onboardingTour.step3Title"),
    subtitle: t("onboardingTour.step3Subtitle"),
    icon: "👥",
    action: t("onboardingTour.inviteAction"),
  },
  {
    title: t("onboardingTour.readyTitle"),
    subtitle: t("onboardingTour.readySubtitle"),
    icon: "✅",
    action: t("onboardingTour.finishAction"),
  },
]);

/* ---- 状态 ---- */
const currentStep = ref(0);
const skipped = ref(false);

const step = computed(() => steps.value[currentStep.value]);
const stepCount = computed(() => steps.value.length);
const isLastStep = computed(() => currentStep.value === steps.value.length - 1);
const isFirstStep = computed(() => currentStep.value === 0);
const progressPct = computed(() => ((currentStep.value + 1) / steps.value.length) * 100);

/* ---- 操作 ---- */
function nextStep() {
  if (isLastStep.value) {
    finish();
    return;
  }
  if (currentStep.value === 1) {
    // "创建项目" 按钮触发项目创建
    emit("createProject");
    return;
  }
  currentStep.value++;
}

function prevStep() {
  if (currentStep.value > 0) currentStep.value--;
}

function skip() {
  skipped.value = true;
  finish();
}

function finish() {
  // 持久化标记（按工作空间隔离）
  try {
    localStorage.setItem(`onboarding-done:${props.workspaceId}`, "1");
  } catch {
    // localStorage 不可用则静默
  }
  emit("close");
}

/* ---- 持久化检查（导出供父组件判断是否需要展示） ---- */
function hasCompleted(): boolean {
  try {
    return localStorage.getItem(`onboarding-done:${props.workspaceId}`) === "1";
  } catch {
    return false;
  }
}

defineExpose({ hasCompleted });
</script>

<template>
  <div class="onboarding-tour">
    <div class="onboarding-tour__backdrop" @click="skip" />
    <div class="onboarding-tour__card">
      <!-- 关闭按钮 -->
        <button class="onboarding-tour__close" :title="t('onboardingTour.skipTitle')" @click="skip"><DynamicIcon name="X" :size="16" /></button>

      <!-- 进度指示 -->
      <div class="onboarding-tour__progress">
        <div class="onboarding-tour__progress-bar">
          <div class="onboarding-tour__progress-fill" :style="{ width: progressPct + '%' }" />
        </div>
        <span class="onboarding-tour__progress-label">{{ currentStep + 1 }} / {{ stepCount }}</span>
      </div>

      <!-- 步骤内容 -->
      <div class="onboarding-tour__body">
        <div class="onboarding-tour__icon">{{ step.icon }}</div>
        <h2 class="onboarding-tour__title">{{ step.title }}</h2>
        <p class="onboarding-tour__subtitle">{{ step.subtitle }}</p>
      </div>

      <!-- 操作区 -->
      <div class="onboarding-tour__actions">
        <AppButton
          v-if="!isFirstStep"
          variant="secondary"
          @click="prevStep"
        >
          {{ t("onboardingTour.prevAction") }}
        </AppButton>
        <AppButton
          @click="nextStep"
        >
          {{ step.action || t("onboardingTour.nextAction") }}
        </AppButton>
        <AppButton
          v-if="!isLastStep"
          variant="ghost"
          size="sm"
          @click="skip"
        >
          {{ t("onboardingTour.skipTitle") }}
        </AppButton>
      </div>
    </div>
  </div>
</template>

<style scoped>
.onboarding-tour {
  position: fixed;
  inset: 0;
  z-index: 2000;
  display: flex;
  align-items: center;
  justify-content: center;
}
.onboarding-tour__backdrop {
  position: absolute;
  inset: 0;
  background: rgba(15, 23, 42, 0.6);
  backdrop-filter: blur(2px);
}
.onboarding-tour__card {
  position: relative;
  background: var(--bg-surface-1);
  border-radius: var(--radius-lg);
  padding: 32px 28px 24px;
  max-width: 480px;
  width: calc(100% - 40px);
  box-shadow: var(--shadow-overlay-200);
  z-index: 1;
}
.onboarding-tour__close {
  position: absolute;
  top: 12px;
  right: 12px;
  width: 28px;
  height: 28px;
  display: flex;
  align-items: center;
  justify-content: center;
  background: none;
  border: none;
  color: var(--txt-tertiary);
  font-size: 14px;
  cursor: pointer;
  border-radius: 50%;
}
.onboarding-tour__close:hover {
  background: var(--bg-surface-3);
}
.onboarding-tour__progress {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 20px;
}
.onboarding-tour__progress-bar {
  flex: 1;
  height: 4px;
  background: var(--bg-surface-3);
  border-radius: 2px;
  overflow: hidden;
}
.onboarding-tour__progress-fill {
  height: 100%;
  background: var(--brand-500);
  transition: width 0.3s ease;
}
.onboarding-tour__progress-label {
  font-size: 11px;
  color: var(--txt-tertiary);
  white-space: nowrap;
}
.onboarding-tour__body {
  text-align: center;
  margin-bottom: 24px;
}
.onboarding-tour__icon {
  font-size: 36px;
  margin-bottom: 12px;
}
.onboarding-tour__title {
  font-size: 17px;
  font-weight: 600;
  margin: 0 0 8px;
  color: var(--txt-primary);
}
.onboarding-tour__subtitle {
  font-size: 13px;
  color: var(--txt-secondary);
  line-height: 1.6;
  margin: 0;
}
.onboarding-tour__actions {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  flex-wrap: wrap;
}
</style>
