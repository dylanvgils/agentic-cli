##############################
# dind
##############################
FROM docker:<versions.docker>-dind-rootless AS dind

USER root

RUN \
  # Strip every setuid/setgid bit
  find / -xdev -type f -perm /6000 -exec chmod u-s,g-s {} + \
  \
  # Grant the id-map helpers only the capability each needs
  && apk add --no-cache --virtual .setcap libcap-setcap \
  && setcap cap_setuid=ep /usr/bin/newuidmap \
  && setcap cap_setgid=ep /usr/bin/newgidmap \
  && setcap -v cap_setuid=ep /usr/bin/newuidmap \
  && setcap -v cap_setgid=ep /usr/bin/newgidmap \
  && apk del --no-cache .setcap \
  \
  # Fail the build if any setuid/setgid binary is left
  && test -z "$(find / -xdev -type f -perm /6000)" \
  \
  # Let any host uid create its data-root in the volume
  && chmod 1777 /home/rootless/.local/share/docker

USER rootless
