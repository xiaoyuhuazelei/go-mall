<script setup lang="ts">
/**
 * 商城页脚：品牌信息、常用入口和购物说明。
 * 移动端预留底部安全区，避免内容被固定 Tab Bar 遮挡。
 */
import AppIcon from './AppIcon.vue'
import BrandMark from './BrandMark.vue'

const year = new Date().getFullYear()
</script>

<template>
  <footer class="site-footer">
    <div class="container site-footer__grid">
      <div class="site-footer__brand">
        <BrandMark inverse />
        <p>把日常，过成喜欢的样子。</p>
        <span class="site-footer__note">
          <AppIcon name="shield" :size="14" />
          精致选物 · 真实库存 · 安心下单
        </span>
      </div>

      <div class="site-footer__col">
        <h3>逛一逛</h3>
        <RouterLink to="/">首页</RouterLink>
        <RouterLink :to="{ name: 'products' }">全部商品</RouterLink>
        <RouterLink :to="{ name: 'products', query: { sort: 'sales' } }">热销榜单</RouterLink>
      </div>

      <div class="site-footer__col">
        <h3>我的</h3>
        <RouterLink :to="{ name: 'cart' }">购物车</RouterLink>
        <RouterLink :to="{ name: 'orders' }">我的订单</RouterLink>
        <RouterLink :to="{ name: 'account' }">个人中心</RouterLink>
      </div>

      <div class="site-footer__col">
        <h3>购物体验</h3>
        <span>商品价格与库存实时同步</span>
        <span>收货信息仅用于本次订单</span>
        <span>订单状态随时可查</span>
      </div>
    </div>

    <div class="container site-footer__bottom">
      <span>© {{ year }} MALL 选物</span>
      <span>一点喜欢，一点日常。</span>
    </div>
  </footer>
</template>

<style scoped>
.site-footer {
  margin-top: 4rem;
  padding: 3.5rem 0 1.4rem;
  background: var(--ink);
  color: rgba(255, 248, 236, 0.72);
}

.site-footer__grid {
  display: grid;
  grid-template-columns: 1.5fr 1fr 1fr 1.25fr;
  gap: 2.5rem;
  padding-bottom: 2.5rem;
  border-bottom: 1px solid rgba(255, 248, 236, 0.12);
}

.site-footer__brand p {
  margin-top: 1rem;
  color: rgba(255, 248, 236, 0.72);
  font-family: var(--font-display);
  font-size: 1rem;
  letter-spacing: 0.02em;
}

.site-footer__note {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  margin-top: 1rem;
  color: rgba(255, 248, 236, 0.45);
  font-size: 0.72rem;
}

.site-footer__col {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 0.65rem;
  font-size: 0.8rem;
}

.site-footer__col h3 {
  margin-bottom: 0.2rem;
  color: var(--paper);
  font-size: 0.78rem;
  font-weight: 700;
  letter-spacing: 0.12em;
}

.site-footer__col a {
  color: rgba(255, 248, 236, 0.62);
  transition: color 0.2s ease;
}

.site-footer__col a:hover {
  color: var(--amber);
}

.site-footer__col span {
  color: rgba(255, 248, 236, 0.48);
  line-height: 1.5;
}

.site-footer__bottom {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  padding-top: 1.25rem;
  color: rgba(255, 248, 236, 0.38);
  font-size: 0.7rem;
  letter-spacing: 0.04em;
}

@media (max-width: 900px) {
  .site-footer__grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 768px) {
  .site-footer {
    margin-top: 2.5rem;
    padding-bottom: calc(5.5rem + env(safe-area-inset-bottom));
  }

  .site-footer__grid {
    grid-template-columns: 1fr;
    gap: 1.7rem;
  }

  .site-footer__col {
    gap: 0.5rem;
  }

  .site-footer__bottom {
    flex-direction: column;
    align-items: flex-start;
    gap: 0.35rem;
  }
}
</style>
