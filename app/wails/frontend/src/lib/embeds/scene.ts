// Draws an STL model with three.js for the model viewer (decision 0038).
// It renders only when something changes (a drag, a zoom, a resize), so an
// idle model costs nothing, and dispose() gives the WebGL context back:
// a page can hold only about 16 at once.

import {
  BufferGeometry,
  Color,
  DirectionalLight,
  HemisphereLight,
  LineBasicMaterial,
  LineSegments,
  Mesh,
  MeshStandardMaterial,
  PerspectiveCamera,
  Scene,
  Vector3,
  WebGLRenderer,
  WireframeGeometry,
} from 'three'
import { STLLoader } from 'three/addons/loaders/STLLoader.js'
import { OrbitControls } from 'three/addons/controls/OrbitControls.js'
import type { Camera } from './model'

export interface ModelView {
  /** the bounding box's sides, in the file's units */
  size: [number, number, number]
  triangles: number
  /** reset puts the camera back where it started */
  reset(): void
  dispose(): void
}

export interface SceneOptions {
  color: string
  wireframe: boolean
  camera: Camera
}

const fov = 35

/** readSTL parses a binary or ASCII STL file; it throws when the file holds no triangles. */
export function readSTL(data: ArrayBuffer): BufferGeometry {
  let geometry: BufferGeometry
  try {
    geometry = new STLLoader().parse(data)
  } catch {
    throw new Error('this is not an STL file')
  }
  if (!geometry.attributes.position || geometry.attributes.position.count < 3) {
    geometry.dispose()
    throw new Error('the file holds no triangles')
  }
  // Many files carry zero normals: work them out from the triangles.
  geometry.computeVertexNormals()
  return geometry
}

/** showModel draws geometry on canvas, which fills its parent element. */
export function showModel(canvas: HTMLCanvasElement, geometry: BufferGeometry, o: SceneOptions): ModelView {
  let renderer: WebGLRenderer
  try {
    renderer = new WebGLRenderer({ canvas, antialias: true, alpha: true })
  } catch {
    geometry.dispose()
    throw new Error('3D is not available here (no WebGL): open it')
  }
  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2))

  geometry.computeBoundingBox()
  const box = geometry.boundingBox!
  const size = box.getSize(new Vector3())
  geometry.translate(...box.getCenter(new Vector3()).negate().toArray())
  geometry.computeBoundingSphere()
  const radius = geometry.boundingSphere!.radius || 1

  const scene = new Scene()
  const material = new MeshStandardMaterial({ color: new Color(o.color), roughness: 0.6, metalness: 0.1, flatShading: true })
  scene.add(new Mesh(geometry, material))
  let wire: WireframeGeometry | undefined
  let wireMaterial: LineBasicMaterial | undefined
  if (o.wireframe) {
    wire = new WireframeGeometry(geometry)
    wireMaterial = new LineBasicMaterial({ color: 0x000000, transparent: true, opacity: 0.25 })
    scene.add(new LineSegments(wire, wireMaterial))
  }
  scene.add(new HemisphereLight(0xffffff, 0x404040, 1.6))

  const camera = new PerspectiveCamera(fov, 1, radius / 100, radius * 100)
  // A light that follows the camera: the side you look at is always lit.
  const headlight = new DirectionalLight(0xffffff, 1.8)
  headlight.position.set(0.5, 1, 1)
  camera.add(headlight)
  scene.add(camera)

  const controls = new OrbitControls(camera, canvas)
  // The wheel scrolls the note until the model is clicked; then it zooms,
  // until the pointer leaves the model.
  controls.enableZoom = false
  const arm = () => (controls.enableZoom = true)
  const disarm = () => (controls.enableZoom = false)
  canvas.addEventListener('pointerdown', arm)
  canvas.addEventListener('pointerleave', disarm)

  const render = () => renderer.render(scene, camera)
  controls.addEventListener('change', render)

  const reset = () => {
    const distance = radius / Math.sin(((fov / 2) * Math.PI) / 180)
    camera.up.set(...o.camera.up)
    camera.position.set(...o.camera.dir).normalize().multiplyScalar(distance * 1.1)
    controls.target.set(0, 0, 0)
    controls.update()
    render()
  }

  const parent = canvas.parentElement!
  const resize = () => {
    const w = parent.clientWidth
    const h = parent.clientHeight
    if (!w || !h) return
    renderer.setSize(w, h, false)
    camera.aspect = w / h
    camera.updateProjectionMatrix()
    render()
  }
  const observer = new ResizeObserver(resize)
  observer.observe(parent)
  resize()
  reset()

  return {
    size: [size.x, size.y, size.z],
    triangles: geometry.attributes.position.count / 3,
    reset,
    dispose() {
      observer.disconnect()
      canvas.removeEventListener('pointerdown', arm)
      canvas.removeEventListener('pointerleave', disarm)
      controls.dispose()
      geometry.dispose()
      material.dispose()
      wire?.dispose()
      wireMaterial?.dispose()
      renderer.dispose()
      renderer.forceContextLoss()
    },
  }
}
