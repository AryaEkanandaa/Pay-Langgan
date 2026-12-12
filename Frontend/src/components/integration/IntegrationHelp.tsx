import type { ReactNode } from 'react'
import { ChevronDown } from 'lucide-react'
import CodeBlock from '../ui/CodeBlock'
import GlassPanel from '../ui/GlassPanel'
import { bodySnippet, cspDirectives, headerSnippet } from '../../lib/embedSnippets'
import { API_BASE_URL } from '../../lib/api'

const errorListener = "document.addEventListener('paylanggan:error', (event) => {\n  console.warn('PayLanggan:', event.detail.message)\n})"

function Item({ title, children }: { title: string; children: ReactNode }) {
  return <details className="doc-line group border-t first:border-t-0">
    <summary className="flex min-h-11 cursor-pointer list-none items-center justify-between gap-3 rounded-[8px] py-3 text-left text-[14px] font-medium text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand [&::-webkit-details-marker]:hidden">
      {title}
      <ChevronDown size={18} aria-hidden="true" className="shrink-0 text-body motion-safe:transition-transform motion-safe:duration-200 group-open:rotate-180" />
    </summary>
    <div className="space-y-3 pb-4 text-[13px] leading-6 text-body">{children}</div>
  </details>
}

/** "Butuh bantuan?": the troubleshooting and extra snippets, one symptom per item. */
export default function IntegrationHelp({ publicId }: { publicId?: string }) {
  const csp = cspDirectives(window.location.origin, API_BASE_URL)
  const wordpressHeader = headerSnippet('wordpress', '').note
  const wordpressBody = bodySnippet('wordpress', { tag: 'button', attrs: [] }).note
  return <GlassPanel className="!p-4 sm:!p-6">
    <h2 className="text-[16px] font-semibold text-ink">Butuh bantuan?</h2>
    <div className="mt-2">
      <Item title="Tombol tidak muncul atau tidak membuka pembayaran">
        <p>Skrip header harus ada di halaman yang sama dengan tombol. Pastikan juga ID integrasi belum dicabut.</p>
        <p>Jika website Anda memakai Content-Security-Policy, ikuti langkah di item tentang CSP di bawah.</p>
      </Item>
      <Item title="Memasang di WordPress">
        <p>Pilih tab WordPress di langkah 1 dan 2.</p>
        <ul className="list-disc space-y-1 pl-5">
          <li><span className="font-medium text-ink">Skrip header:</span> {wordpressHeader}</li>
          <li><span className="font-medium text-ink">Tombol atau tabel harga:</span> {wordpressBody}</li>
        </ul>
      </Item>
      <Item title="Website memakai Content-Security-Policy">
        <p>Tambahkan sumber berikut ke direktif yang sudah ada.</p>
        <CodeBlock code={csp} language="CSP" label="direktif CSP" />
        <p>Jika halaman penjualan dimuat di dalam <code>iframe</code> ber-<code>sandbox</code>, sertakan <code>allow-scripts</code>, <code>allow-same-origin</code>, <code>allow-popups</code>, dan <code>allow-top-navigation</code>.</p>
      </Item>
      <Item title={'Tabel harga menampilkan "Paket belum tersedia."'}>
        <p>Periksa bahwa plan masih aktif dan dapat dijual. Plan yang gagal dimuat tidak ditampilkan.</p>
      </Item>
      <Item title="Status pemasangan tidak berubah">
        <p>Domain yang didaftarkan harus sama persis dengan alamat halaman, termasuk <code>www</code> dan <code>https</code>.</p>
        <p>Buka halaman website Anda sekali, tunggu sebentar, lalu klik "Periksa sekarang". Skrip melapor paling sering sekali per menit.</p>
      </Item>
      <Item title="Menambahkan tombol portal pelanggan">
        <p>Pelanggan masuk lewat tautan email untuk melihat langganan dan invoice. Pasang skrip header yang sama, lalu tambahkan tombol ini.</p>
        <CodeBlock code={'<button data-pl-portal>Kelola langganan saya</button>'} label="tombol portal pelanggan" />
        {publicId && <a className="inline-flex rounded text-[13px] font-semibold text-brand hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand dark:text-blue-300" href={`/portal/${encodeURIComponent(publicId)}`} target="_blank" rel="noopener noreferrer">Buka portal pelanggan</a>}
      </Item>
      <Item title="Melihat pesan galat di browser">
        <p>Tambahkan kode ini untuk menampilkan pesan galat PayLanggan di console browser.</p>
        <CodeBlock code={errorListener} language="JS" label="pemantau galat" />
      </Item>
    </div>
  </GlassPanel>
}
