<template>
  <div class="login-layout">
    <!-- Logo - Top Left -->
    <div class="header-logo">
      <img src="@/assets/img/domus.png" alt="Domus" class="logo-image" />
      <span class="logo-wordmark">Domus</span>
    </div>

    <!-- Header Links - Top Right -->
    <div class="header-links">
      <div class="language-switch">
        <button @click="toggleLanguageMenu" class="header-link" :title="currentLangOption?.label">
          <span class="lang-flag-icon">{{ currentLangOption?.flag }}</span>
          <span class="link-text">{{ currentLangOption?.shortLabel }}</span>
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"
            stroke-linecap="round">
            <polyline points="6 9 12 15 18 9" />
          </svg>
        </button>

        <!-- Language Dropdown -->
        <div v-if="showLanguageMenu" class="language-dropdown">
          <div v-for="lang in languageOptions" :key="lang.value" @click="selectLanguage(lang.value)"
            class="language-option" :class="{ active: currentLanguage === lang.value }">
            <span class="lang-flag">{{ lang.flag }}</span>
            <span class="lang-label">{{ lang.label }}</span>
            <span v-if="currentLanguage === lang.value" class="check-icon">✓</span>
          </div>
        </div>
      </div>
    </div>

    <!-- Left Showcase Section -->
    <div class="showcase-section">
      <div class="showcase-content">
        <h1 class="showcase-headline">{{ $t('platform.subtitle') }}</h1>
        <p class="showcase-description">{{ $t('platform.description') }}</p>

        <ul class="capability-list">
          <li class="capability-item">
            <span class="capability-index">01</span>
            <span class="capability-text">{{ $t('platform.rag') }}</span>
          </li>
          <li class="capability-item">
            <span class="capability-index">02</span>
            <span class="capability-text">{{ $t('platform.agent') }}</span>
          </li>
          <li class="capability-item">
            <span class="capability-index">03</span>
            <span class="capability-text">{{ $t('platform.wiki') }}</span>
          </li>
          <li class="capability-item">
            <span class="capability-index">04</span>
            <span class="capability-text">{{ $t('platform.hybridSearch') }}</span>
          </li>
        </ul>
      </div>
    </div>

    <!-- Right Form Section -->
    <div class="form-section">
      <div class="form-panel">
        <!-- Login Card -->
        <div class="form-card" v-if="!isRegisterMode">
          <!-- 登录已有账号时保留邀请上下文。 -->
          <div v-if="inviteLookup" class="invite-banner">
            <t-icon name="link" class="invite-banner__icon" />
            <div class="invite-banner__text">
              <div class="invite-banner__title">
                {{ $t('inviteRegister.bannerTitle', { tenant: inviteLookup.tenant_name || '' }) }}
              </div>
              <div class="invite-banner__hint">
                {{ $t('inviteRegister.bannerHintLogin') }}
              </div>
            </div>
          </div>
          <div v-else-if="inviteLookupError" class="invite-banner invite-banner--error">
            {{ inviteLookupError }}
          </div>
          <div class="form-header">
            <h2 class="form-title">{{ $t('auth.login') }}</h2>
            <p class="form-welcome">{{ $t('auth.subtitle') }}</p>
            <p v-if="registrationEnabled" class="form-hint">{{ $t('auth.loginHint') }}</p>
          </div>

          <div class="form-content">
            <t-form ref="formRef" :data="formData" :rules="formRules" @submit="handleLogin" layout="vertical"
              label-align="top">
              <t-form-item :label="$t('auth.email')" name="email">
                <t-input v-model="formData.email" :placeholder="$t('auth.emailPlaceholder')" type="text"
                  autocomplete="email" size="large" :disabled="loading" />
              </t-form-item>

              <t-form-item :label="$t('auth.password')" name="password">
                <t-input v-model="formData.password" :placeholder="$t('auth.passwordPlaceholder')" type="password"
                  autocomplete="current-password" size="large" :disabled="loading" @enter="handleLogin" />
              </t-form-item>

              <t-button type="submit" theme="primary" size="large" block :loading="loading" class="submit-button">
                {{ loading ? $t('auth.loggingIn') : $t('auth.login') }}
              </t-button>

              <div class="register-cta" v-if="registrationEnabled">
                <div class="register-cta__divider">
                  <span>{{ $t('auth.firstTime') }}</span>
                </div>
                <t-button theme="default" variant="outline" size="large" block class="register-cta__button"
                  :disabled="loading" @click="toggleMode">
                  {{ $t('auth.createAccount') }}
                </t-button>
              </div>

              <div v-if="oidcEnabled" class="oidc-divider">
                <span>{{ $t('auth.orContinueWith') }}</span>
              </div>

              <t-button v-if="oidcEnabled" theme="default" size="large" block :loading="oidcLoading" :disabled="loading"
                class="oidc-button" @click="handleOIDCLogin">
                {{ oidcLoading ? $t('auth.redirectingToOIDC') : oidcLoginText }}
              </t-button>
            </t-form>

            <!-- Features list -->
            <div class="login-features">
              <div class="feature-item">
                <span class="feature-icon">✓</span>
                <span class="feature-text">{{ $t('platform.multimodalParsing') }}</span>
              </div>
              <div class="feature-item">
                <span class="feature-icon">✓</span>
                <span class="feature-text">{{ $t('platform.hybridSearchEngine') }}</span>
              </div>
              <div class="feature-item">
                <span class="feature-icon">✓</span>
                <span class="feature-text">{{ $t('platform.ragQandA') }}</span>
              </div>
            </div>
          </div>
        </div>

        <!-- Registration must be allowed for this mode and invitation. -->
        <div class="form-card" v-if="isRegisterMode && registrationEnabled">
          <!-- Share-link banner: shown only when ?token= resolved to a
               real invitation row. Sits above the form header so the
               invitee instantly sees who invited them and into which
               workspace, without bumping the existing register UX. -->
          <div v-if="inviteLookup" class="invite-banner">
            <t-icon name="link" class="invite-banner__icon" />
            <div class="invite-banner__text">
              <div class="invite-banner__title">
                {{ $t('inviteRegister.bannerTitle', { tenant: inviteLookup.tenant_name || '' }) }}
              </div>
              <div class="invite-banner__hint">
                {{ $t('inviteRegister.bannerHint') }}
              </div>
            </div>
          </div>
          <div v-else-if="inviteLookupError" class="invite-banner invite-banner--error">
            {{ inviteLookupError }}
          </div>
          <div class="form-header">
            <h2 class="form-title">{{ $t('auth.createAccount') }}</h2>
            <p class="form-subtitle">{{ $t('auth.registerSubtitle') }}</p>
          </div>

          <div class="form-content">
            <t-form ref="registerFormRef" :data="registerData" :rules="registerRules" @submit="handleRegister"
              layout="vertical" label-align="top">
              <t-form-item :label="$t('auth.username')" name="username">
                <t-input v-model="registerData.username" :placeholder="$t('auth.usernamePlaceholder')" size="large"
                  :disabled="loading" />
              </t-form-item>

              <t-form-item :label="$t('auth.email')" name="email">
                <t-input v-model="registerData.email" :placeholder="$t('auth.emailPlaceholder')" type="text"
                  autocomplete="email" size="large" :disabled="loading" />
              </t-form-item>

              <t-form-item :label="$t('auth.password')" name="password">
                <t-input v-model="registerData.password" :placeholder="$t('auth.passwordPlaceholder')" type="password"
                  autocomplete="new-password" size="large" :disabled="loading" />
              </t-form-item>

              <t-form-item :label="$t('auth.confirmPassword')" name="confirmPassword">
                <t-input v-model="registerData.confirmPassword" :placeholder="$t('auth.confirmPasswordPlaceholder')"
                  type="password" autocomplete="new-password" size="large" :disabled="loading"
                  @enter="handleRegister" />
              </t-form-item>

              <t-button type="submit" theme="primary" size="large" block :loading="loading" class="submit-button">
                {{ loading ? $t('auth.registering') : $t('auth.register') }}
              </t-button>
            </t-form>

            <div class="form-footer">
              <span>{{ $t('auth.haveAccount') }}</span>
              <a href="#" @click.prevent="toggleMode" class="link-button">
                {{ $t('auth.backToLogin') }}
              </a>
            </div>

            <!-- Features list for register -->
            <div class="login-features">
              <div class="feature-item">
                <span class="feature-icon">✓</span>
                <span class="feature-text">{{ $t('platform.independentTenant') }}</span>
              </div>
              <div class="feature-item">
                <span class="feature-icon">✓</span>
                <span class="feature-text">{{ $t('platform.fullApiAccess') }}</span>
              </div>
              <div class="feature-item">
                <span class="feature-icon">✓</span>
                <span class="feature-text">{{ $t('platform.knowledgeBaseManagement') }}</span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, nextTick, onMounted, onBeforeUnmount, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { MessagePlugin } from 'tdesign-vue-next'
import { useRoleLabel } from '@/composables/useRoleLabel'
import { notifyLoginSuccess } from '@/utils/loginNotify'
import { canRegister } from './registrationPolicy'
import { newPasswordRules } from '@/utils/passwordPolicy'
import {
  login,
  register,
  getOIDCAuthorizationURL,
  getOIDCConfig,
  autoSetup,
  getAuthConfig,
  userInfoFromApi,
  getInvitationByToken,
  registerByInvite,
  type InviteLookup,
} from '@/api/auth'
import { useAuthStore } from '@/stores/auth'
import { useI18n } from 'vue-i18n'
import { getApiBaseUrl } from '@/utils/api-base'
import { normalizeMainLocale, setI18nLanguage } from '@/i18n'

const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()
const { t, tm, locale } = useI18n()
const { formatRole, roleIcon } = useRoleLabel()

// Form references
const formRef = ref()
const registerFormRef = ref()

// State management
const loading = ref(false)
const oidcLoading = ref(false)
const isRegisterMode = ref(false)
const showLanguageMenu = ref(false)
const oidcEnabled = ref(false)
const oidcProviderName = ref('')
// Wait for configuration before showing a registration entry.
const registrationMode = ref('')
const registrationEnabled = computed(() => canRegister(registrationMode.value, !!inviteLookup.value))
const complexPasswordEnabled = ref(false)

// invite-link state. When the URL carries ?token=xxx we resolve it to
// the originating tenant + role and switch the form into a "register
// via invitation" mode when invitation registration is enabled. Submitting the register
// form with this set hits /auth/register-by-invite (auto-login on
// success) instead of /auth/register.
const inviteToken = ref('')
const inviteLookup = ref<InviteLookup | null>(null)
const inviteLookupError = ref('')
const inviteLookupLoading = ref(false)

// Language options
const languageOptions = [
  { value: 'zh-CN', label: '简体中文', shortLabel: '中文', flag: '🇨🇳' },
  { value: 'zh-TW', label: '繁體中文', shortLabel: '繁中', flag: '繁' },
  { value: 'en-US', label: 'English', shortLabel: 'EN', flag: '🇺🇸' },
  { value: 'ru-RU', label: 'Русский', shortLabel: 'RU', flag: '🇷🇺' },
  { value: 'ko-KR', label: '한국어', shortLabel: '한국어', flag: '🇰🇷' },
  { value: 'ja-JP', label: '日本語', shortLabel: '日本語', flag: '🇯🇵' }
]

const currentLanguage = computed(() => locale.value)
const oidcLoginText = computed(() => {
  if (oidcProviderName.value) {
    return t('auth.oidcLoginWithProvider', { provider: oidcProviderName.value })
  }
  return t('auth.oidcLogin')
})
const currentLangOption = computed(() => languageOptions.find(l => l.value === currentLanguage.value))

// Login form data
const formData = reactive<{ [key: string]: any }>({
  email: '',
  password: '',
})

// Register form data
const registerData = reactive<{ [key: string]: any }>({
  username: '',
  email: '',
  password: '',
  confirmPassword: ''
})

// Login form validation rules
const formRules = computed(() => ({
  email: [
    { required: true, message: t('auth.emailRequired'), type: 'error' },
    { email: true, message: t('auth.emailInvalid'), type: 'error' }
  ],
  password: [
    { required: true, message: t('auth.passwordRequired'), type: 'error' },
    { min: 8, message: t('auth.passwordMinLength'), type: 'error' },
    { max: 32, message: t('auth.passwordMaxLength'), type: 'error' }
  ],
}))

// Register form validation rules
const registerRules = computed(() => ({
  username: [
    { required: true, message: t('auth.usernameRequired'), type: 'error' },
    { min: 2, message: t('auth.usernameMinLength'), type: 'error' },
    { max: 20, message: t('auth.usernameMaxLength'), type: 'error' },
    {
      pattern: /^[a-zA-Z0-9_\u4e00-\u9fa5]+$/,
      message: t('auth.usernameInvalid'),
      type: 'error'
    }
  ],
  email: [
    { required: true, message: t('auth.emailRequired'), type: 'error' },
    { email: true, message: t('auth.emailInvalid'), type: 'error' }
  ],
  password: newPasswordRules(t, complexPasswordEnabled.value),
  confirmPassword: [
    { required: true, message: t('auth.confirmPasswordRequired'), type: 'error' },
    {
      validator: (val: string) => val === registerData.password,
      message: t('auth.passwordMismatch'),
      type: 'error'
    }
  ]
}))

// Toggle login/register mode
const toggleMode = () => {
  isRegisterMode.value = !isRegisterMode.value && registrationEnabled.value

  Object.keys(registerData).forEach(key => {
    (registerData as any)[key] = ''
  })
}

// Toggle language menu
const toggleLanguageMenu = () => {
  showLanguageMenu.value = !showLanguageMenu.value
}

// Select language
const selectLanguage = async (lang: string) => {
  showLanguageMenu.value = false
  const requested = normalizeMainLocale(lang)
  try {
    const applied = await setI18nLanguage(requested)
    if (applied === requested) {
      MessagePlugin.success(t('language.languageSaved'))
    }
  } catch (err) {
    console.error('[Domus] Failed to switch language:', err)
    MessagePlugin.error(t('common.failed'))
  }
}

// Close language menu when clicking outside
const handleClickOutside = (event: MouseEvent) => {
  const target = event.target as HTMLElement
  if (!target.closest('.language-switch')) {
    showLanguageMenu.value = false
  }
}

// Add click outside listener
onMounted(() => {
  document.addEventListener('click', handleClickOutside)
})

onBeforeUnmount(() => {
  document.removeEventListener('click', handleClickOutside)
})

const persistLoginResponse = async (response: any, skipRedirect = false) => {
  // Backend renamed `tenant` to `active_tenant` and added `memberships`
  // when tenant-level RBAC landed (issue #1303). The two are otherwise
  // identical — `active_tenant` is the tenant whose ID is encoded in the
  // JWT, defaulting to the user's home tenant on a fresh login.
  const activeTenant = response.active_tenant || response.tenant
  if (response.user && response.token) {
    // user.tenant_id must be the user's HOME tenant (the immutable row
    // on the users table); useHomeTenant() and the home-badge logic both
    // assume so. The ACTIVE tenant (which can differ from home when the
    // server honoured a remembered last-active-tenant preference) is
    // expressed separately via setSelectedTenant below.
    const homeTenantIdRaw = response.user.tenant_id ?? activeTenant?.id ?? ''
    authStore.setUser(userInfoFromApi(response.user, homeTenantIdRaw))
    authStore.setToken(response.token)
    if (response.refresh_token) {
      authStore.setRefreshToken(response.refresh_token)
    }
    if (activeTenant) {
      authStore.setTenant({
        id: String(activeTenant.id) || '',
        name: activeTenant.name || '',
        owner_id: response.user.id || '',
        created_at: activeTenant.created_at || new Date().toISOString(),
        updated_at: activeTenant.updated_at || new Date().toISOString()
      })
    } else {
      authStore.setTenant(null)
    }
    if (Array.isArray(response.memberships)) {
      authStore.setMemberships(response.memberships)
    }
    // If the backend dropped us into a non-home tenant (honoured a
    // remembered "last active tenant" preference), set the override so
    // subsequent requests carry X-Tenant-ID and the UI stays consistent.
    // Otherwise clear any stale override left in localStorage by a
    // previous session for a different account.
    const activeIdNum = Number(activeTenant?.id)
    const homeIdNum = Number(homeTenantIdRaw)
    if (Number.isFinite(activeIdNum) && Number.isFinite(homeIdNum) && activeIdNum !== homeIdNum) {
      authStore.setSelectedTenant(activeIdNum, activeTenant?.name || null)
    } else {
      authStore.setSelectedTenant(null, null)
    }
  }

  // Pull runtime capabilities (including whether ordinary users may create
  // workspaces) before entering the main UI so create actions never flash
  // briefly when the deployment is invitation-only.
  await authStore.refreshFromAuthMe()
  await nextTick()
  if (skipRedirect) return
  router.replace(authStore.hasValidTenant ? '/platform/knowledge-bases' : '/onboarding/workspace')
}

const getBackendOIDCRedirectURI = () => `${window.location.origin}${getApiBaseUrl()}/api/v1/auth/oidc/callback`

const loadOIDCConfig = async () => {
  try {
    const response = await getOIDCConfig()
    oidcEnabled.value = !!response.success && !!response.enabled
    oidcProviderName.value = response.provider_display_name || ''
  } catch {
    oidcEnabled.value = false
    oidcProviderName.value = ''
  }
}

// Registration stays hidden if configuration cannot be loaded.
const loadAuthConfig = async () => {
  try {
    const response = await getAuthConfig()
    registrationMode.value = response.success ? response.registration_mode : ''
    complexPasswordEnabled.value = response.complex_password_enabled
  } catch {
    registrationMode.value = ''
    complexPasswordEnabled.value = false
  }
}

const handleOIDCLogin = async () => {
  try {
    oidcLoading.value = true
    const response = await getOIDCAuthorizationURL(getBackendOIDCRedirectURI())
    const authorizationURL = response.authorization_url

    if (!response.success || !authorizationURL) {
      MessagePlugin.error(response.message || t('auth.oidcLoginFailed'))
      return
    }

    // 跳转 IdP 会丢失 URL 中的 token，暂存到 sessionStorage，回调后由 App.vue 兑换。
    if (inviteToken.value) {
      sessionStorage.setItem('domus_pending_invite_token', inviteToken.value)
    }
    window.location.href = authorizationURL
  } catch (error: any) {
    console.error('OIDC 登录跳转失败:', error)
    MessagePlugin.error(error.message || t('auth.oidcLoginFailed'))
  } finally {
    oidcLoading.value = false
  }
}

// 用 token 加入空间并进入应用。会话此时已有效，故即便 token 失效也照常进入（避免困在登录页）。
const acceptAndEnter = async (token: string) => {
  loading.value = true
  try {
    const result = await authStore.acceptInvitationByTokenAndRefresh(token)
    if (result.ok) {
      MessagePlugin.success(t('inviteRegister.joined'))
    } else {
      MessagePlugin.warning(t('inviteRegister.invalidBody'))
    }
  } catch {
    MessagePlugin.warning(t('inviteRegister.invalidBody'))
  } finally {
    loading.value = false
    await nextTick()
    router.replace('/platform/knowledge-bases')
  }
}

// Handle login
const handleLogin = async () => {
  try {
    const valid = await formRef.value?.validate()
    if (valid !== true) return

    loading.value = true

    const response = await login({
      email: formData.email,
      password: formData.password,
    })

    if (response.success) {
      if (inviteToken.value) {
        // 从邀请链接登录：持久化会话后兑换 token 并进入对应空间。
        await persistLoginResponse(response, true)
        await acceptAndEnter(inviteToken.value)
        return
      }
      await persistLoginResponse(response)
      notifyLoginSuccess(response, t, tm, formatRole, roleIcon)
    } else {
      MessagePlugin.error(response.message || t('auth.loginError'))
    }
  } catch (error: any) {
    console.error('登录错误:', error)
    MessagePlugin.error(error.message || t('auth.loginErrorRetry'))
  } finally {
    loading.value = false
  }
}

// Handle registration. Dispatches based on whether the user arrived
// with a share-link token: with token -> register-by-invite (auto-
// login on success); without -> the normal self-service register
// (drops back to the login form for the user to sign in).
const handleRegister = async () => {
  if (!registrationEnabled.value) return
  try {
    const valid = await registerFormRef.value?.validate()
    if (valid !== true) return

    loading.value = true

    if (inviteToken.value) {
      const response = await registerByInvite({
        token: inviteToken.value,
        username: registerData.username,
        email: registerData.email,
        password: registerData.password,
      })
      if (!response.success) {
        MessagePlugin.error(response.message || t('auth.registerFailed'))
        return
      }
      MessagePlugin.success(t('auth.registerSuccess'))
      // register-by-invite returns the same shape as login (token +
      // active_tenant + memberships), so reuse the login persistence
      // path — same store writes, same redirect target.
      await persistLoginResponse(response)
      return
    }

    const response = await register({
      username: registerData.username,
      email: registerData.email,
      password: registerData.password
    })

    if (response.success) {
      MessagePlugin.success(t('auth.registerSuccess'))

      // Switch to login mode and fill in email
      isRegisterMode.value = false
      formData.email = registerData.email

      // Clear register form
      Object.keys(registerData).forEach(key => {
        (registerData as any)[key] = ''
      })
    } else {
      MessagePlugin.error(response.message || t('auth.registerFailed'))
    }
  } catch (error: any) {
    console.error('注册错误:', error)
    MessagePlugin.error(error.message || t('auth.registerError'))
  } finally {
    loading.value = false
  }
}

// Check if already logged in; for lite edition, attempt transparent auto-setup
onMounted(async () => {
  // Share-link landing: ?token=xxx switches the form into invite-
  // register mode before any other auto-flow (logged-in redirect /
  // auto-setup / OIDC) gets a chance to redirect. Resolution failure
  // surfaces inline; the user can still log in normally if they
  // already have an account. We check this BEFORE the isLoggedIn
  // redirect so an existing session doesn't bounce the user to
  // /platform (and possibly back to /login if the session is stale),
  // dropping the invite token along the way.
  const tokenFromQuery = String(route.query.token || '').trim()
  if (tokenFromQuery) {
    inviteToken.value = tokenFromQuery
    inviteLookupLoading.value = true
    // 1. 先校验 token：无效/过期则停在登录页报错，不进注册模式。
    try {
      const resp = await getInvitationByToken(tokenFromQuery)
      if (resp.success && resp.data) {
        inviteLookup.value = resp.data
      } else {
        inviteLookupError.value = resp.message || t('inviteRegister.invalidBody')
        loadOIDCConfig()
        loadAuthConfig()
        return
      }
    } catch {
      inviteLookupError.value = t('inviteRegister.invalidBody')
      loadOIDCConfig()
      loadAuthConfig()
      return
    } finally {
      inviteLookupLoading.value = false
    }

    // 2. 已登录则直接兑换 token 进入空间（三种模式通用）。
    if (authStore.isLoggedIn && (await authStore.refreshFromAuthMe())) {
      await acceptAndEnter(tokenFromQuery)
      return
    }

    // 3. Only enabled registration modes may create an invited account.
    await loadAuthConfig()
    isRegisterMode.value = registrationEnabled.value
    loadOIDCConfig()
    return
  }

  if (authStore.isLoggedIn) {
    router.replace('/platform/knowledge-bases')
    return
  }

  localStorage.removeItem('domus_auto_setup_failed')
  try {
    const response = await autoSetup()
    if (response.success) {
      authStore.setLiteMode(true)
      await persistLoginResponse(response)
      return
    }
  } catch {
    // Auto-setup may be unavailable outside the native Lite shell.
  }

  loadOIDCConfig()
  loadAuthConfig()
})
</script>

<style lang="less" scoped>
.login-layout {
  display: flex;
  width: 100%;
  min-height: 100vh;
  overflow: hidden;
  position: relative;
  background: #ffffff;
  font-family: var(--app-font-family);
  color: #111827;
}

/* ---------------- 左侧品牌区 ---------------- */
.showcase-section {
  flex: 0 0 48%;
  display: flex;
  align-items: center;
  padding: 96px 72px;
  box-sizing: border-box;
  position: relative;
  overflow: hidden;
  background: #fafafa;
  border-right: 1px solid #ededed;
}

.showcase-watermark {
  position: absolute;
  right: -110px;
  bottom: -110px;
  width: 420px;
  height: 420px;
  opacity: 0.05;
  pointer-events: none;
  user-select: none;
}

.showcase-content {
  width: 100%;
  max-width: 480px;
  position: relative;
  z-index: 2;
  display: flex;
  flex-direction: column;
}

.showcase-eyebrow {
  margin: 0 0 28px;
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.16em;
  text-transform: uppercase;
  color: #9ca3af;
}

.showcase-headline {
  margin: 0 0 20px;
  font-size: 34px;
  line-height: 1.35;
  font-weight: 600;
  letter-spacing: -0.02em;
  color: #111827;
}

.showcase-description {
  margin: 0 0 48px;
  font-size: 15px;
  line-height: 1.75;
  color: #6b7280;
}

.capability-list {
  list-style: none;
  margin: 0;
  padding: 0;
  border-top: 1px solid #e5e7eb;
}

.capability-item {
  display: flex;
  align-items: baseline;
  gap: 20px;
  padding: 16px 0;
  border-bottom: 1px solid #e5e7eb;
}

.capability-index {
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.08em;
  color: #c7cbd1;
  font-variant-numeric: tabular-nums;
  min-width: 20px;
}

.capability-text {
  font-size: 14px;
  font-weight: 500;
  color: #374151;
  letter-spacing: 0.01em;
}

/* ---------------- 右侧表单区 ---------------- */
.form-section {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 96px 56px;
  box-sizing: border-box;
  position: relative;
  background: #ffffff;
}

.form-panel {
  width: 100%;
  max-width: 400px;
}

.header-logo {
  position: fixed;
  top: 32px;
  left: 56px;
  z-index: 100;
  display: flex;
  align-items: center;
  gap: 10px;

  .logo-image {
    width: 28px;
    height: 28px;
    object-fit: contain;
  }

  .logo-wordmark {
    font-size: 22px;
    font-weight: 600;
    letter-spacing: 0;
    color: #111827;
  }
}

.header-links {
  position: fixed;
  top: 28px;
  right: 48px;
  display: flex;
  align-items: center;
  gap: 10px;
  z-index: 100;
}

.header-link {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 7px 12px;
  border-radius: 6px;
  background: transparent;
  border: 1px solid transparent;
  color: #6b7280;
  text-decoration: none;
  font-size: 13px;
  font-weight: 500;
  font-family: var(--app-font-family);
  cursor: pointer;
  position: relative;
  transition: color 0.16s ease, border-color 0.16s ease, background-color 0.16s ease;

  svg {
    flex-shrink: 0;
  }

  .link-text {
    line-height: 1;
  }

  &:hover {
    color: #111827;
    background: #fafafa;
    border-color: #e8e8e8;
  }
}

.language-switch {
  position: relative;

  button {
    background: transparent;
    border: 1px solid #e8e8e8;
    color: #6b7280;

    .lang-flag-icon {
      font-size: 15px;
      line-height: 1;
      flex-shrink: 0;
    }

    &:hover {
      color: #111827;
      background: #fafafa;
      border-color: #d9d9d9;
    }

    svg:last-child {
      margin-left: 2px;
      flex-shrink: 0;
    }
  }
}

.language-dropdown {
  position: absolute;
  top: calc(100% + 8px);
  right: 0;
  min-width: 160px;
  background: #ffffff;
  border: 1px solid #e8e8e8;
  border-radius: 8px;
  box-shadow: 0 8px 24px rgba(17, 24, 39, 0.08);
  overflow: hidden;
  z-index: 1000;
}

.language-option {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 14px;
  cursor: pointer;
  font-size: 13px;
  font-family: var(--app-font-family);
  color: #374151;

  .lang-flag {
    font-size: 15px;
    flex-shrink: 0;
  }

  .lang-label {
    flex: 1;
  }

  .check-icon {
    color: #111827;
    font-weight: 700;
    font-size: 12px;
    flex-shrink: 0;
  }

  &:hover {
    background: #f7f7f7;
  }

  &.active {
    background: #f3f4f6;
    color: #111827;
  }
}

.form-card {
  background: #ffffff;
  border: 1px solid #e8e8e8;
  border-radius: 12px;
  padding: 40px 36px;
  box-sizing: border-box;
  box-shadow: 0 1px 2px rgba(17, 24, 39, 0.04);
  width: 100%;
}

.form-header {
  margin-bottom: 28px;
}

.form-title {
  margin: 0 0 8px;
  font-size: 22px;
  font-weight: 600;
  letter-spacing: -0.01em;
  color: #111827;
  line-height: 1.4;
}

.form-welcome,
.form-subtitle {
  margin: 0;
  font-size: 13px;
  line-height: 1.7;
  color: #6b7280;
}

.form-hint {
  margin: 10px 0 0;
  font-size: 12px;
  line-height: 1.6;
  color: #9ca3af;
}

.form-content {
  :deep(.t-form__item) {
    margin-bottom: 18px;
  }

  :deep(.t-form__label) {
    font-size: 12px;
    font-weight: 500;
    color: #6b7280;
    padding-bottom: 6px;
  }

  :deep(.t-input) {
    background: #ffffff;
    border: 1px solid #e5e7eb;
    border-radius: 8px;
    box-shadow: none;
    transition: border-color 0.16s ease, box-shadow 0.16s ease;

    &:hover {
      border-color: #d5d7db;
    }

    &.t-is-focused,
    &:focus-within {
      border-color: #111827;
      box-shadow: 0 0 0 3px rgba(17, 24, 39, 0.06);
    }

    .t-input__inner {
      font-size: 14px;
    }
  }
}

.submit-button {
  margin-top: 4px;
  height: 44px;
  border-radius: 8px;
  font-size: 14px;
  font-weight: 500;
  letter-spacing: 0.01em;
  background: #111827 !important;
  border-color: #111827 !important;
  color: #ffffff !important;
  transition: background-color 0.16s ease;

  &:hover {
    background: #000000 !important;
    border-color: #000000 !important;
  }
}

.register-cta {
  margin-top: 22px;
}

.register-cta__divider {
  position: relative;
  text-align: center;
  margin-bottom: 18px;

  &::before {
    content: '';
    position: absolute;
    top: 50%;
    left: 0;
    right: 0;
    height: 1px;
    background: #f0f0f0;
  }

  span {
    position: relative;
    padding: 0 12px;
    background: #ffffff;
    font-size: 12px;
    color: #9ca3af;
  }
}

.register-cta__button {
  height: 44px;
  border-radius: 8px;
  font-size: 14px;
  border-color: #e5e7eb !important;
  color: #374151 !important;

  &:hover {
    border-color: #111827 !important;
    color: #111827 !important;
    background: #ffffff !important;
  }
}

.oidc-divider {
  position: relative;
  text-align: center;
  margin: 22px 0 18px;

  &::before {
    content: '';
    position: absolute;
    top: 50%;
    left: 0;
    right: 0;
    height: 1px;
    background: #f0f0f0;
  }

  span {
    position: relative;
    padding: 0 12px;
    background: #ffffff;
    font-size: 12px;
    color: #9ca3af;
  }
}

.oidc-button {
  height: 44px;
  border-radius: 8px;
  font-size: 14px;
  border-color: #e5e7eb !important;
  color: #374151 !important;
}

.login-features {
  margin-top: 28px;
  padding-top: 22px;
  border-top: 1px solid #f0f0f0;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.feature-item {
  display: flex;
  align-items: center;
  gap: 10px;
}

.feature-icon {
  width: 16px;
  height: 16px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  background: #f3f4f6;
  color: #6b7280;
  font-size: 10px;
  font-weight: 700;
  flex-shrink: 0;
}

.feature-text {
  font-size: 12px;
  line-height: 1.6;
  color: #9ca3af;
}

.invite-banner {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 12px 14px;
  margin-bottom: 22px;
  border-radius: 8px;
  background: #fafafa;
  border: 1px solid #ececec;
  color: #374151;
}

.invite-banner--error {
  background: #fef7f7;
  border-color: #f6dcdc;
  color: #b42318;
}

.invite-banner__icon {
  margin-top: 2px;
  font-size: 15px;
  flex-shrink: 0;
  color: #9ca3af;
}

.invite-banner__text {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.invite-banner__title {
  font-size: 13px;
  font-weight: 500;
  color: #374151;
}

.invite-banner__hint {
  font-size: 12px;
  line-height: 1.6;
  color: #9ca3af;
}

.form-footer {
  margin-top: 24px;
  display: flex;
  justify-content: center;
  gap: 6px;
  font-size: 13px;
  color: #9ca3af;
}

.link-button {
  color: #111827;
  text-decoration: none;
  font-weight: 500;

  &:hover {
    text-decoration: underline;
  }
}

/* ---------------- 响应式 ---------------- */
@media (max-width: 1024px) {
  .showcase-section {
    flex: 0 0 44%;
    padding: 80px 48px;
  }

  .showcase-headline {
    font-size: 28px;
  }

  .form-section {
    padding: 88px 40px;
  }

  .header-logo {
    left: 40px;
  }

  .header-links {
    right: 40px;
  }
}

@media (max-width: 860px) {
  .header-logo, .header-links { position: absolute; }

  .login-layout {
    flex-direction: column;
  }

  .showcase-section {
    flex: none;
    padding: 108px 28px 40px;
    border-right: none;
    border-bottom: 1px solid #ededed;
  }

  .showcase-watermark {
    display: none;
  }

  .showcase-headline {
    font-size: 24px;
  }

  .showcase-description {
    margin-bottom: 32px;
  }

  .capability-list {
    display: none;
  }

  .form-section {
    padding: 36px 20px 56px;
  }

  .form-panel {
    max-width: 100%;
  }

  .form-card {
    border: none;
    box-shadow: none;
    padding: 0;
    background: transparent;
  }

  .header-logo {
    top: 24px;
    left: 24px;
  }

  .header-links {
    top: 20px;
    right: 20px;
  }
}

@media (max-width: 768px) {
  .login-layout {
    flex-direction: column;
    padding-top: 64px;
    box-sizing: border-box;
  }
  .form-section { order: -1; padding: 36px 24px; }
  .form-panel { max-width: 400px; }
  .showcase-section { padding: 24px; }
  .showcase-headline { font-size: 20px; margin-bottom: 8px; }
  .showcase-description { margin: 0; font-size: 13px; }
  .header-logo { top: 16px; }
  .header-links { top: 14px; }
}

@media (max-width: 480px) {
  .header-links {
    .link-text { display: none; }
  }
}
</style>

<style lang="less">
/* 深色模式：保持同一套灰阶关系，仅反相底色 */
html[theme-mode="dark"] {
  .login-layout {
    background: #0f0f10;
    color: #f5f5f5;
  }

  .showcase-section {
    background: #141415;
    border-right-color: #232325;
  }

  .showcase-watermark {
    opacity: 0.08;
  }

  .showcase-eyebrow {
    color: #6b7280;
  }

  .showcase-headline {
    color: #f5f5f5;
  }

  .showcase-description {
    color: #9ca3af;
  }

  .capability-list {
    border-top-color: #262628;
  }

  .capability-item {
    border-bottom-color: #262628;
  }

  .capability-text {
    color: #d1d5db;
  }

  .capability-index {
    color: #4b5563;
  }

  .form-section {
    background: #0f0f10;
  }

  .form-card {
    background: #171718;
    border-color: #262628;
    box-shadow: none;
  }

  .form-title {
    color: #f5f5f5;
  }

  .form-welcome,
  .form-subtitle {
    color: #9ca3af;
  }

  .form-hint,
  .feature-text {
    color: #6b7280;
  }

  .login-features {
    border-top-color: #262628;
  }

  .feature-icon {
    background: #262628;
    color: #9ca3af;
  }

  .register-cta__divider span,
  .oidc-divider span {
    background: #171718;
    color: #6b7280;
  }

  .register-cta__button,
  .oidc-button {
    border-color: #2f3033 !important;
    color: #d1d5db !important;
  }

  .login-layout .form-content .t-input {
    background: #1d1d1f;
    border-color: #2f3033;
  }

  .header-logo .logo-wordmark {
    color: #f5f5f5;
  }

  .header-link {
    color: #9ca3af;

    &:hover {
      color: #f5f5f5;
      background: #1c1c1e;
      border-color: #2a2a2c;
    }
  }

  .language-switch button {
    border-color: #2a2a2c;
    color: #9ca3af;
  }

  .language-dropdown {
    background: #1b1b1d;
    border-color: #2a2a2c;
  }

  .language-option {
    color: #d1d5db;

    &:hover {
      background: #232325;
    }

    &.active {
      background: #262628;
      color: #f5f5f5;
    }
  }

  .link-button {
    color: #f5f5f5;
  }
}
</style>
