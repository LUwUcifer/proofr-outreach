from app.embed import DIM, embed


def test_shape_and_norm():
    vec, backend = embed("hello world")
    assert len(vec) == DIM
    assert backend in {"fallback", "bge-small"}
    norm = sum(v * v for v in vec) ** 0.5
    assert abs(norm - 1.0) < 1e-6


def test_similar_texts_are_closer_than_unrelated():
    a, _ = embed("python backend engineer")
    b, _ = embed("backend engineer writes python")
    c, _ = embed("completely unrelated medical devices")
    dot = lambda x, y: sum(p * q for p, q in zip(x, y))
    assert dot(a, b) > dot(a, c)