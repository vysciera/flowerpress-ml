<script setup>
import { computed, onMounted, watch } from 'vue'
import ConfirmDialog from './components/ConfirmDialog.vue'
import ImageLightbox from './components/ImageLightbox.vue'
import SiteShell from './components/SiteShell.vue'
import { configureUnauthorizedHandler } from './lib/api.js'
import { closeLightbox } from './state/lightbox.js'
import { articleEditSlug, articleSlug, installNavigationListeners, navigate, projectEditSlug, projectSlug, route } from './state/router.js'
import { loadSession, session, setUser } from './state/session.js'
import AboutEditor from './views/AboutEditor.vue'
import AboutView from './views/AboutView.vue'
import AccountDashboard from './views/AccountDashboard.vue'
import AccountSettings from './views/AccountSettings.vue'
import AccountSiteSettings from './views/AccountSiteSettings.vue'
import AccountMedia from './views/AccountMedia.vue'
import AccountDrafts from './views/AccountDrafts.vue'
import AccountProjectIndex from './views/AccountProjectIndex.vue'
import AccountBulk from './views/AccountBulk.vue'
import AccountExhibitions from './views/AccountExhibitions.vue'
import AccountHealth from './views/AccountHealth.vue'
import AccountTransmissions from './views/AccountTransmissions.vue'
import AccountScrollLaboratory from './views/AccountScrollLaboratory.vue'
import ProjectsView from './views/ProjectsView.vue'
import ArticlesView from './views/ArticlesView.vue'
import ArticleFormView from './views/ArticleFormView.vue'
import ExhibitionsView from './views/ExhibitionsView.vue'
import ExhibitionView from './views/ExhibitionView.vue'
import FlowersView from './views/FlowersView.vue'
import HouseView from './views/HouseView.vue'
import LoginView from './views/LoginView.vue'
import NotFoundView from './views/NotFoundView.vue'
import ProjectFormView from './views/ProjectFormView.vue'
import ProjectView from './views/ProjectView.vue'
import ProjectIDRedirectView from './views/ProjectIDRedirectView.vue'
import RegisterView from './views/RegisterView.vue'
import ResetPasswordView from './views/ResetPasswordView.vue'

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
  if (/^\/project-id\/\d+\/?$/.test(route.path)) return ProjectIDRedirectView
  if (articleSlug(route.path)) return ProjectView
  if (projectSlug(route.path)) return ProjectView
  if (articleEditSlug(route.path)) return ArticleFormView
  if (projectEditSlug(route.path)) return ProjectFormView

  switch (route.path) {
    case '/':
    case '/archive':
      queueMicrotask(() => navigate('/projects', { replace: true, bypassGuard: true }))
      return ProjectsView
    case '/projects':
      return ProjectsView
    case '/articles':
    case '/articles/':
      return ArticlesView
    case '/house':
      return HouseView
    case '/internal-topology':
      queueMicrotask(() => navigate('/house', { replace: true, bypassGuard: true }))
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
  <ImageLightbox />
  <ConfirmDialog />
</template>
