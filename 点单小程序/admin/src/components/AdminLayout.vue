<template>
  <div class="atelier">
    <aside class="atelier-sidebar">
      <div class="atelier-brand">
        <router-link to="/orders" class="atelier-logo">
          <span>SUXU</span><small>素序商家后台</small>
        </router-link>
        <el-button type="text" class="mobile-signout" @click="signOut">退出登录</el-button>
      </div>
      <nav aria-label="商家后台导航">
        <router-link v-for="item in navigation" :key="item.path" :to="item.path">
          <i :class="item.icon" aria-hidden="true"></i>
          <span>{{ item.name }}</span>
        </router-link>
      </nav>
      <div class="sidebar-footer">
        <div class="identity"><span aria-hidden="true">S</span><strong>{{ username }}</strong></div>
        <el-button type="text" @click="signOut">退出登录 <i class="el-icon-top-right" aria-hidden="true"></i></el-button>
      </div>
    </aside>
    <div class="atelier-body">
      <main class="atelier-main"><router-view/></main>
    </div>
  </div>
</template>

<script>
import {logout} from '@/api/auth'
export default {data:()=>({navigation:[{path:'/orders',name:'预约工作台',icon:'el-icon-s-order'},{path:'/products',name:'商品与库存',icon:'el-icon-goods'},{path:'/overview',name:'营业概览',icon:'el-icon-data-analysis'},{path:'/settings',name:'店铺设置',icon:'el-icon-setting'}]}),computed:{username(){return this.$store.state.UBD.user&&this.$store.state.UBD.user.username||'主理人'}},methods:{async signOut(){try{await logout();this.$store.commit('UBD/clearAuthSession');this.$router.replace('/login')}catch(e){this.$message.error(e.message)}}}}
</script>
