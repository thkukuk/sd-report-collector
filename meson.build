project(
  'sd-report-collector',
  meson_version : '>= 0.61.0',
  default_options : [
                  'prefix=/usr',
                  'sysconfdir=/etc',
                  'localstatedir=/var'],
  license : ['Apache-2.0'],
  version : '0.13',
)


go = find_program('go')

source_root = meson.project_source_root()

pkglibexecdir = get_option('prefix') / get_option('libexecdir') / meson.project_name()
pkgdatadir = get_option('datadir') / meson.project_name()

go_env = environment()
go_env.set('GOFLAGS', '')
# github.com/openSUSE/libeconf tags releases as bare vX.Y.Z at the repo
# root, even though the Go module lives in the go/econf subdirectory. 'go
# get -u' also probes the bare repo root as a candidate module path, which
# proxy.golang.org 404s, falls through to a direct git fetch, and then
# fails to verify against sum.golang.org (which never cached that bogus
# whole-repo-as-module result). Skip sumdb verification for this module so
# 'meson compile update' doesn't abort on that probe.
go_env.set('GONOSUMDB', 'github.com/openSUSE/libeconf*')
# Builds run with build_always_stale, so 'meson install' re-invokes 'go
# build' even when already compiled. Under 'sudo meson install', ninja runs
# with privileges dropped to the invoking user but $HOME still set to
# root's, so Go's default $HOME-derived cache path is unwritable. Pin
# GOCACHE inside the build directory instead, which the invoking user owns
# regardless of $HOME.
go_env.set('GOCACHE', meson.project_build_root() / 'go-cache')

binaries = {
  'sd-report-certs': get_option('bindir'),
  'sd-report-collector': pkglibexecdir,
  'sd-report-dashboard': pkglibexecdir,
  'sd-report-influxdb': pkglibexecdir,
  'sd-report-mqtt': pkglibexecdir,
  'sd-report-mqtt-client': get_option('bindir'),
}

version_ldflags = '-X sd-report-collector/internal/version.Name=' + meson.project_name() + ' -X sd-report-collector/internal/version.Version=' + meson.project_version() + ' -X sd-report-collector/internal/config.pluginDir=' + pkglibexecdir

built_binaries = {}
foreach name, install_subdir : binaries
  built_binaries += {name: custom_target(name,
    output: name,
    command: [go, '-C', source_root, 'build', '-buildmode=pie',
              '-ldflags', version_ldflags,
              '-o', meson.current_build_dir() / name, './cmd/' + name],
    env: go_env,
    build_always_stale: true,
    build_by_default: true,
    install: true,
    install_dir: install_subdir,
    install_mode: 'rwxr-xr-x',
  )}
endforeach

test('go test', go,
  args: ['-C', source_root, 'test', './...'],
  env: go_env,
)

run_target('fmt', command: [go, '-C', source_root, 'fmt', './...'], env: go_env)
run_target('tidy', command: [go, '-C', source_root, 'mod', 'tidy'], env: go_env)
run_target('update', command: [go, '-C', source_root, 'get', '-v', '-u', './...'], env: go_env)

subdir('dist')
subdir('man')
