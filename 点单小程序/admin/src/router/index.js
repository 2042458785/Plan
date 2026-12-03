import Vue from 'vue';
import VueRouter from 'vue-router';
import { Message } from 'element-ui';
import store from '@/store';
import { session } from '@/api/auth';
import Layout from '@/components/AdminLayout.vue';
Vue.use(VueRouter);
let verifiedToken = '';
const router = new VueRouter({
  mode: 'history',
  base: process.env.BASE_URL,
  routes: [
    { path: '/login', component: () => import('@/views/LoginView.vue'), meta: { title: '商家登录' } },
    {
      path: '/',
      component: Layout,
      meta: { requireAuth: true },
      children: [
        { path: '', redirect: 'orders' },
        {
          path: 'orders',
          component: () => import('@/views/OrdersView.vue'),
          meta: { title: '预约工作台', requireAuth: true }
        },
        {
          path: 'products',
          component: () => import('@/views/ProductsView.vue'),
          meta: { title: '商品与库存', requireAuth: true }
        },
        {
          path: 'overview',
          component: () => import('@/views/OverviewView.vue'),
          meta: { title: '营业概览', requireAuth: true }
        },
        {
          path: 'settings',
          component: () => import('@/views/SettingsView.vue'),
          meta: { title: '店铺设置', requireAuth: true }
        }
      ]
    },
    { path: '*', redirect: '/orders' }
  ]
});
router.beforeEach(async (to, from, next) => {
  document.title = `素序 · ${to.meta.title || '商家工作室'}`;
  const token = store.getters['UBD/getUserToken'];
  if (to.path === '/login') {
    if (token && verifiedToken === token) {
      next('/orders');
      return;
    }
    next();
    return;
  }
  if (to.matched.some(r => r.meta.requireAuth)) {
    if (!token) {
      verifiedToken = '';
      next({ path: '/login', query: to.fullPath !== '/orders' ? { redirect: to.fullPath } : undefined });
      return;
    }
    if (verifiedToken === token) {
      next();
      return;
    }
    try {
      await session();
      verifiedToken = token;
      next();
    } catch (error) {
      if (error && error.status === 401) {
        verifiedToken = '';
        store.commit('UBD/clearAuthSession');
        next({ path: '/login', query: { redirect: to.fullPath, expired: '1' } });
      } else {
        Message.error((error && error.message) || '网络连接异常，请稍后重试');
        next(from.matched.length ? false : undefined);
      }
    }
  } else next();
});
window.addEventListener('suxu:unauthorized', () => {
  verifiedToken = '';
  if (router.currentRoute.path !== '/login') {
    router
      .replace({
        path: '/login',
        query: { redirect: router.currentRoute.fullPath, expired: '1' }
      })
      .catch(() => {});
  }
});
export function resetSessionVerification() {
  verifiedToken = '';
}
export default router;
