<script setup>
import { computed, defineAsyncComponent, onMounted, watch } from 'vue'
import ConfirmDialog from './components/ConfirmDialog.vue'
import ImageLightbox from './components/ImageLightbox.vue'
import SiteShell from './components/SiteShell.vue'
import RouteLoadingFlash from './components/RouteLoadingFlash.vue'
import AsyncRouteError from './components/AsyncRouteError.vue'
import ActionFlash from './components/ActionFlash.vue'
import { configureUnauthorizedHandler } from './lib/api.js'
import { closeLightbox } from './state/lightbox.js'
import { operation } from './state/operation.js'
import { articleEditSlug, articleSlug, installNavigationListeners, navigate, projectEditSlug, projectSlug, route } from './state/router.js'
import { loadSession, session, setUser } from './state/session.js'
function lazyRoute(loader) {
  return defineAsyncComponent({
    loader,
    delay: 0,
    timeout: 15000,
    errorComponent: AsyncRouteError,
  })
}

const AboutEditor = lazyRoute(() => import('./views/AboutEditor.vue'))
const AboutView = lazyRoute(() => import('./views/AboutView.vue'))
const AccountDashboard = lazyRoute(() => import('./views/AccountDashboard.vue'))
const AccountSettings = lazyRoute(() => import('./views/AccountSettings.vue'))
const AccountSiteSettings = lazyRoute(() => import('./views/AccountSiteSettings.vue'))
const AccountMedia = lazyRoute(() => import('./views/AccountMedia.vue'))
const AccountCollections = lazyRoute(() => import('./views/AccountCollections.vue'))
const AccountDrafts = lazyRoute(() => import('./views/AccountDrafts.vue'))
const AccountProjectIndex = lazyRoute(() => import('./views/AccountProjectIndex.vue'))
const AccountBulk = lazyRoute(() => import('./views/AccountBulk.vue'))
const AccountExhibitions = lazyRoute(() => import('./views/AccountExhibitions.vue'))
const AccountHealth = lazyRoute(() => import('./views/AccountHealth.vue'))
const AccountTransmissions = lazyRoute(() => import('./views/AccountTransmissions.vue'))
const AccountScrollLaboratory = lazyRoute(() => import('./views/AccountScrollLaboratory.vue'))
const ProjectsView = lazyRoute(() => import('./views/ProjectsView.vue'))
const ArticlesView = lazyRoute(() => import('./views/ArticlesView.vue'))
const ArticleFormView = lazyRoute(() => import('./views/ArticleFormView.vue'))
const ExhibitionsView = lazyRoute(() => import('./views/ExhibitionsView.vue'))
const ExhibitionView = lazyRoute(() => import('./views/ExhibitionView.vue'))
const FlowersView = lazyRoute(() => import('./views/FlowersView.vue'))
const HouseView = lazyRoute(() => import('./views/HouseView.vue'))
const LoginView = lazyRoute(() => import('./views/LoginView.vue'))
const NotFoundView = lazyRoute(() => import('./views/NotFoundView.vue'))
const ProjectFormView = lazyRoute(() => import('./views/ProjectFormView.vue'))
const ProjectView = lazyRoute(() => import('./views/ProjectView.vue'))
const RegisterView = lazyRoute(() => import('./views/RegisterView.vue'))
const ResetPasswordView = lazyRoute(() => import('./views/ResetPasswordView.vue'))

installNavigationListeners()
configureUnauthorizedHandler(() => {
  setUser(null)
  void navigate(`/login?expired=1&redirect=${encodeURIComponent(route.path + route.search)}`, {
    replace: true,
    bypassGuard: true,
  })
})

function protectedPath() {
  return route.path === '/account'
    || route.path === '/account/settings'
    || route.path === '/account/site'
    || route.path === '/account/drafts'
    || route.path === '/account/projects'
    || route.path === '/account/articles'
    || route.path === '/account/unlisted'
    || route.path === '/account/archived'
    || route.path === '/account/media'
    || route.path === '/account/collections'
    || route.path === '/account/about'
    || route.path === '/account/exhibitions'
    || route.path === '/account/bulk'
    || route.path === '/account/health'
    || route.path === '/account/listening'
    || route.path === '/account/transmissions'
    || route.path === '/account/scroll-laboratory'
    || route.path === '/projects/new'
    || route.path === '/articles/new'
    || Boolean(projectEditSlug(route.path))
    || Boolean(articleEditSlug(route.path))
}

const currentView = computed(() => {
  if (!session.loaded) return null
  if (protectedPath() && !session.authenticated) {
    queueMicrotask(() => navigate(`/login?redirect=${encodeURIComponent(route.path + route.search)}`, {
      replace: true,
      bypassGuard: true,
    }))
    return LoginView
  }
  if (route.path === '/register' && !session.setupRequired && !session.authenticated) {
    queueMicrotask(() => navigate('/login', { replace: true, bypassGuard: true }))
    return LoginView
  }
  if (route.path === '/login' && session.authenticated) {
    queueMicrotask(() => navigate('/account', { replace: true, bypassGuard: true }))
    return AccountDashboard
  }
  if (/^\/exhibitions\/[^/]+\/?$/.test(route.path)) return ExhibitionView
  if (articleSlug(route.path)) return ProjectView
  if (projectSlug(route.path)) return ProjectView
  if (articleEditSlug(route.path)) return ArticleFormView
  if (projectEditSlug(route.path)) return ProjectFormView

  switch (route.path) {
    case '/':
      queueMicrotask(() => navigate('/projects', { replace: true, bypassGuard: true }))
      return ProjectsView
    case '/projects':
      return ProjectsView
    case '/articles':
    case '/articles/':
      return ArticlesView
    case '/house':
      return HouseView
    case '/exhibitions':
    case '/exhibitions/':
      return ExhibitionsView
    case '/about':
    case '/about/':
      return AboutView
    case '/flowers':
    case '/flowers/':
      return FlowersView
    case '/login':
      return LoginView
    case '/register':
      return RegisterView
    case '/reset-password':
      return ResetPasswordView
    case '/account':
      return AccountDashboard
    case '/account/settings':
      return AccountSettings
    case '/account/site':
      return AccountSiteSettings
    case '/account/drafts':
      return AccountDrafts
    case '/account/projects':
    case '/account/articles':
    case '/account/unlisted':
    case '/account/archived':
      return AccountProjectIndex
    case '/account/media':
      return AccountMedia
    case '/account/collections':
      return AccountCollections
    case '/account/about':
      return AboutEditor
    case '/account/exhibitions':
      return AccountExhibitions
    case '/account/bulk':
      return AccountBulk
    case '/account/health':
      return AccountHealth
    case '/account/listening':
      queueMicrotask(() => navigate('/account/transmissions', { replace: true, bypassGuard: true }))
      return AccountTransmissions
    case '/account/transmissions':
      return AccountTransmissions
    case '/account/scroll-laboratory':
      return AccountScrollLaboratory
    case '/projects/new':
      return ProjectFormView
    case '/articles/new':
      return ArticleFormView
    default:
      return NotFoundView
  }
})
const routeKey = computed(() => route.path + route.search)
const showOperationFlash = computed(() => operation.active)

watch(() => route.path, () => {
  closeLightbox()
  document.title = route.path === '/'
    ? 'new origami.'
    : `${route.path.split('/').filter(Boolean).at(-1) || 'new origami.'} — new origami.`
}, { immediate: true })

onMounted(loadSession)
</script>

<template>
  <SiteShell><component :is="currentView" :key="routeKey" /></SiteShell>
  <RouteLoadingFlash :active="showOperationFlash" />
  <ActionFlash />
  <ImageLightbox />
  <ConfirmDialog />
</template>
