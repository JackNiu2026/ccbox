FROM python:3.12-slim
ENV PYTHONUNBUFFERED=1 PYTHONDONTWRITEBYTECODE=1 OMP_NUM_THREADS=2 OPENBLAS_NUM_THREADS=1
RUN apt-get update && apt-get install -y --no-install-recommends libgomp1 ca-certificates && \
    python -m pip install --no-cache-dir libretranslate==1.11.0 && \
    useradd --create-home --uid 10001 translator
USER translator
ENV HOME=/home/translator
WORKDIR /home/translator
# Fail the image build if the upstream registry is unreachable or a pair is missing.
RUN python -c "from libretranslate.init import check_and_install_models; from argostranslate.package import get_installed_packages; check_and_install_models(load_only_lang_codes=['en','zh']); assert {('zh','en'),('en','zh')} <= {(m.from_code,m.to_code) for m in get_installed_packages()}"
# The language list can be complete while MiniSBD still needs a first-use download.
RUN python -c "from argostranslate.translate import translate; assert translate('你好。','zh','en'); assert translate('Hello.','en','zh')"
RUN --network=none python -c "from argostranslate.translate import translate; assert translate('测试。','zh','en'); assert translate('Test.','en','zh')"
COPY probe.py ./probe.py
ENTRYPOINT ["libretranslate", "--host", "0.0.0.0", "--port", "5000", "--load-only", "en,zh", "--disable-web-ui", "--disable-files-translation", "--char-limit", "1600", "--threads", "4"]
