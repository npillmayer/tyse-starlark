inputs = (blocks.one("term"), blocks.one("definition"))
gutter = mm(3)

def plan(r):
    a = r.intrinsic(r.args.term)
    b = r.intrinsic(r.args.definition)
    left = a.max_content
    right = compose.remaining(r.width, left, gutter)
    if (left > px(0) and 3 * left <= r.width and
        right > px(0) and right >= b.min_content):
        bounds = compose.widths(compose.extent(left, gutter, b.min_content),
                                compose.extent(left, gutter, b.max_content))
        return bounds, left, right
    bounds = compose.widths(max(a.min_content, b.min_content),
                            max(a.max_content, b.max_content))
    return bounds, r.width, None

def intrinsic(r):
    bounds, _, _ = plan(r)
    return bounds

def compose_box(r):
    _, left, right = plan(r)
    term = r.layout_at(r.args.term, left)
    if right == None:
        return compose.vbox(term, r.layout_at(r.args.definition, r.width))
    return compose.hbox(term, compose.hspace(gutter),
                        r.layout_at(r.args.definition, right))
