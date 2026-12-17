<script lang="ts">
  // A contact's avatar (decision 0102): its initials on a tint of a
  // palette colour picked from its ID, the same on every device.
  import { avatarColor, initials } from '../../lib/contacts'

  let { id, name, size = 2.25 }: { id: string; name: string; /** rem */ size?: number } = $props()
</script>

<span class="avatar" style:--ac={avatarColor(id)} style:--size="{size}rem" aria-hidden="true">{initials(name)}</span>

<style>
  .avatar {
    display: inline-flex;
    flex: none;
    align-items: center;
    justify-content: center;
    width: var(--size);
    height: var(--size);
    border-radius: 50%;
    background: color-mix(in srgb, var(--ac) 16%, var(--panel));
    color: var(--ac);
    font-weight: 600;
    font-size: calc(var(--size) * 0.36);
    letter-spacing: 0.02em;
    user-select: none;
  }
</style>
