<script setup lang="ts">
/**
 * 忘记密码页 — 提交邮箱触发密码重置邮件。
 */

import { ref } from "vue";

import { authApi } from "@/api/services/auth";
import { ApiError } from "@/api/client";
import { useTranslation } from "@/composables/useTranslation";

const { t } = useTranslation();

const email = ref("");
const loading = ref(false);
const sent = ref(false);
const errorMsg = ref("");

async function onSubmit() {
  errorMsg.value = "";
  if (!email.value.trim()) {
    errorMsg.value = t("auth.forgotPassword.emailRequired");
    return;
  }

  loading.value = true;
  try {
    await authApi.forgotPassword(email.value.trim());
    sent.value = true;
  } catch (e) {
    errorMsg.value = e instanceof ApiError ? e.message : t("auth.networkError");
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <div class="auth-page">
    <div class="auth-card">
      <div class="brand">
        <span class="brand__mark">YD</span>
        <h1 class="brand__name">{{ t("auth.forgotPassword.title") }}</h1>
        <p class="brand__slogan">{{ t("auth.forgotPassword.subtitle") }}</p>
      </div>

      <!-- 发送成功 -->
      <div v-if="sent" class="success-state">
        <div class="success-icon">✓</div>
        <p class="success-text">
          {{ t("auth.forgotPassword.sentMessagePrefix") }} <strong>{{ email }}</strong>
        </p>
        <p class="success-hint">{{ t("auth.forgotPassword.sentHint") }}</p>
        <router-link to="/login" class="back-link">{{ t("auth.forgotPassword.backToLogin") }}</router-link>
      </div>

      <!-- 表单 -->
      <form v-else @submit.prevent="onSubmit">
        <label class="field">
          <span class="field__label">{{ t("auth.forgotPassword.registeredEmail") }}</span>
          <input
            v-model.trim="email"
            type="email"
            required
            placeholder="you@example.com"
            autocomplete="email"
          />
        </label>

        <p v-if="errorMsg" class="error">{{ errorMsg }}</p>

        <button class="submit" type="submit" :disabled="loading">
          {{ loading ? t("auth.forgotPassword.sending") : t("auth.forgotPassword.sendBtn") }}
        </button>
      </form>

      <p v-if="!sent" class="footer-link">
        {{ t("auth.forgotPassword.remembered") }}<router-link to="/login">{{ t("auth.forgotPassword.backToLogin") }}</router-link>
      </p>
    </div>
  </div>
</template>

<style scoped>
.auth-page {
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--surface-2);
}

.auth-card {
  width: 380px;
  padding: 32px;
  border-radius: var(--radius-lg);
  border: 1px solid var(--border-subtle);
  background: var(--surface-1);
  box-shadow: var(--shadow-card);
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.brand {
  text-align: center;
  margin-bottom: 4px;
}

.brand__mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 44px;
  height: 44px;
  border-radius: var(--radius-md);
  background: var(--brand-500);
  color: var(--text-on-brand);
  font-weight: 700;
}

.brand__name {
  margin: 10px 0 4px;
  font-size: 18px;
  color: var(--text-primary);
}

.brand__slogan {
  margin: 0;
  font-size: 12px;
  color: var(--text-tertiary);
}

.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.field__label {
  font-size: 13px;
  color: var(--text-secondary);
}

.field input {
  height: 38px;
  padding: 0 12px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border-default);
  background: var(--surface-1);
  color: var(--text-primary);
  outline: none;
  font-size: 14px;
}

.field input:focus {
  border-color: var(--brand-500);
  box-shadow: 0 0 0 3px var(--brand-50);
}

.error {
  margin: 0;
  font-size: 13px;
  color: var(--danger-500);
}

.submit {
  width: 100%;
  height: 40px;
  border: none;
  border-radius: var(--radius-sm);
  background: var(--brand-500);
  color: var(--text-on-brand);
  font-size: 14px;
  font-weight: 500;
  cursor: pointer;
}

.submit:hover:not(:disabled) {
  background: var(--brand-600);
}

.submit:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.success-state {
  text-align: center;
  padding: 16px 0;
}

.success-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  border-radius: 50%;
  background: var(--success-50);
  color: var(--success-500);
  font-size: 24px;
  margin-bottom: 12px;
}

.success-text {
  font-size: 14px;
  color: var(--text-primary);
  line-height: 1.6;
  margin: 0 0 8px;
}

.success-hint {
  font-size: 12px;
  color: var(--text-tertiary);
  margin: 0 0 16px;
}

.back-link {
  font-size: 13px;
  color: var(--brand-500);
}

.footer-link {
  margin: 0;
  font-size: 13px;
  color: var(--text-tertiary);
  text-align: center;
}
</style>
