import {
  ArrowLeftRight,
  Droplets,
  Factory,
  FileText,
  Flame,
  Gem,
  History,
  Landmark,
  LayoutDashboard,
  PiggyBank,
  Settings,
  TrendingUp,
  Users,
  Wallet,
  Wrench,
  HandCoins,
} from 'lucide-react'

// ikon tiap menu dan kelompok menu di sidebar (kode sama dengan constants/roles)
export const IKON_MENU = {
  dashboard: LayoutDashboard,
  kas: Wallet,
  stok: Gem,
  talangan: ArrowLeftRight,
  riwayat_stok: History,
  cuci: Droplets,
  lebur: Flame,
  service: Wrench,
  riwayat_kas: Wallet,
  riwayat_talangan: ArrowLeftRight,
  riwayat_pj: History,
  laporan: FileText,
  hutang: HandCoins,
  investor: PiggyBank,
  labarugi: TrendingUp,
  akun: Users,
}

export const IKON_GRUP = {
  dashboard: LayoutDashboard,
  transaksi: ArrowLeftRight,
  produksi: Factory,
  riwayat: History,
  keuangan: Landmark,
  pengaturan: Settings,
}
