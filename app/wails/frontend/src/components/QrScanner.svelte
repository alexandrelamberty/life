<script lang="ts">
  // A pairing QR code read with the camera (decision 0071): the back camera
  // in a video, a frame every 400 ms scaled down and sent to Go
  // (DeviceService.ScanFrame), which reads the code; onfound gets the
  // pairing link. On Android the app grants the web view the camera after
  // asking the user. Closing it stops the camera.
  import Dialog from './Dialog.svelte'
  import { DeviceService, message } from '../lib/api'
  import { frameSize } from '../lib/devices'

  let { onfound, onclose }: { onfound: (link: string) => void; onclose: () => void } = $props()

  let video: HTMLVideoElement | undefined = $state()
  let error = $state('')
  let waiting = $state(true)

  $effect(() => {
    if (!video) return
    const v = video
    let stream: MediaStream | null = null
    let timer = 0
    let busy = false
    let stopped = false
    const canvas = document.createElement('canvas')

    async function tick() {
      if (busy || stopped || v.readyState < 2) return
      const { w, h } = frameSize(v.videoWidth, v.videoHeight)
      if (!w) return
      busy = true
      try {
        canvas.width = w
        canvas.height = h
        canvas.getContext('2d')?.drawImage(v, 0, 0, w, h)
        const link = await DeviceService.ScanFrame(canvas.toDataURL('image/jpeg', 0.85))
        if (link && !stopped) {
          stopped = true
          onfound(link)
        }
      } catch (e) {
        error = message(e) // a QR code that is not a pairing link: keep looking
      } finally {
        busy = false
      }
    }

    ;(async () => {
      if (!navigator.mediaDevices?.getUserMedia) {
        error = 'This device offers no camera to the app. Paste the pairing link instead.'
        waiting = false
        return
      }
      try {
        stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: 'environment' }, audio: false })
        if (stopped) {
          stream.getTracks().forEach((t) => t.stop())
          return
        }
        v.srcObject = stream
        await v.play()
        waiting = false
        timer = window.setInterval(tick, 400)
      } catch (e) {
        waiting = false
        error = `The camera could not start: ${message(e)}. Allow the camera for Life, or paste the pairing link instead.`
      }
    })()

    return () => {
      stopped = true
      clearInterval(timer)
      stream?.getTracks().forEach((t) => t.stop())
    }
  })
</script>

<Dialog labelledby="qr-scan-title" {onclose}>
  <h2 id="qr-scan-title">Scan the pairing code</h2>
  <p class="muted">
    On a paired admin device, open Settings → Devices → Pair a device; or on the server, run
    <code>lifed pair --qr --url https://…</code>. Hold the code in the frame.
  </p>
  <!-- svelte-ignore a11y_media_has_caption -->
  <video bind:this={video} playsinline muted class:hidden={waiting && !error}></video>
  {#if waiting && !error}<p class="muted">Starting the camera…</p>{/if}
  {#if error}<p class="error">{error}</p>{/if}
  <div class="row"><button onclick={onclose}>Cancel</button></div>
</Dialog>

<style>
  h2 {
    margin: 0 0 0.5rem;
    font-size: 1.1em;
  }
  video {
    width: 100%;
    aspect-ratio: 1;
    object-fit: cover;
    border-radius: var(--radius);
    background: #000;
  }
  video.hidden {
    visibility: hidden;
    height: 0;
  }
  .row {
    display: flex;
    justify-content: flex-end;
    margin-top: 0.75rem;
  }
</style>
