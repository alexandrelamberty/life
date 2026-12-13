// Settings → Devices (decisions 0070, 0071): the order of the server's
// devices, and the frames the QR scanner sends to Go.
import type { Device } from '../../bindings/life/core/syncapi/models'

/** sortDevices: this device first, then active app devices, then DAV app
 * passwords, revoked ones last; by name within each group. */
export function sortDevices(ds: Device[]): Device[] {
  const rank = (d: Device) => (d.self ? 0 : d.revoked ? 3 : d.scope === 'dav' ? 2 : 1)
  return [...ds].sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name))
}

/** frameSize scales a camera frame down so its longer side is at most max
 * pixels: enough for a QR code at arm's length, small to send to Go. */
export function frameSize(width: number, height: number, max = 800): { w: number; h: number } {
  if (width <= 0 || height <= 0) return { w: 0, h: 0 }
  const k = Math.min(1, max / Math.max(width, height))
  return { w: Math.round(width * k), h: Math.round(height * k) }
}
